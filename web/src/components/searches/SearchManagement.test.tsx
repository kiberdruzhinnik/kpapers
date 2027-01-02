import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"
import type { Feed, MonthThreads, Search, SearchResults } from "@/lib/api"
import { SearchManagement } from "./SearchManagement"

const feeds: Feed[] = [
  { id: "feed-1", display_name: "Ada Lovelace", description: "", active: true, refresh_interval_seconds: null },
  { id: "feed-2", display_name: "Grace Hopper", description: "", active: true, refresh_interval_seconds: null },
  { id: "feed-3", display_name: "Archived Author", description: "", active: false, refresh_interval_seconds: null },
]

const trackedSearch: Search = {
  id: "search-1",
  feed_id: "feed-1",
  feed_name: "Ada Lovelace",
  term: "средство",
  year: 2026,
  last_attempt_at: "2026-11-29T10:00:00Z",
  last_result: "success",
  last_error: null,
}

function response(body: unknown, status = 200) {
  return new Response(body === null ? null : JSON.stringify(body), {
    status,
    headers: body === null ? {} : { "Content-Type": "application/json" },
  })
}

function emptyMonths(): MonthThreads[] {
  return Array.from({ length: 12 }, (_, index) => ({ month: index + 1, threads: [], source_linked: false, manual_thread_url: null }))
}

function sampleResults(): SearchResults {
  const months = emptyMonths()
  months[2].threads = [{
    id: "thread-march",
    title: "Складчина «Весна» — март 2026",
    canonical_url: "https://forum.example/threads/vesna.102/",
    month: 3,
    first_seen_at: "2026-11-29T10:00:00Z",
    last_seen_at: "2026-11-29T10:00:00Z",
  }]
  months[2].source_linked = true
  months[2].manual_thread_url = "https://hq017.skladchik.org/threads/march-manual.30/"
  months[0].manual_thread_url = "https://hq017.skladchik.org/threads/january.10/"
  months[11].threads = [{
    id: "thread-december-one",
    title: "Складчина «Зима» (декабрь 2026)",
    canonical_url: "https://forum.example/threads/zima.101/",
    month: 12,
    first_seen_at: "2026-11-29T10:00:00Z",
    last_seen_at: "2026-11-29T10:00:00Z",
  }, {
    id: "thread-december-two",
    title: "Складчина «Второй декабрь» (декабрь 2026)",
    canonical_url: "https://forum.example/threads/vtoroj-dekabr.104/",
    month: 12,
    first_seen_at: "2026-11-29T10:00:00Z",
    last_seen_at: "2026-11-29T10:00:00Z",
  }]
  return { search: trackedSearch, months }
}

function installApi() {
  let searches = [structuredClone(trackedSearch)]
  let interval = 3600
  let failIntervalSave = false
  const results = sampleResults()
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input)
    const method = init?.method ?? "GET"
    if (path === "/api/management/searches" && method === "GET") return response(searches)
    if (path === "/api/management/searches" && method === "POST") {
      const payload = JSON.parse(String(init?.body)) as { feed_id: string; term: string; year: number }
      if (payload.term === "taken") return response(null, 409)
      if (!payload.term.trim() || payload.year < 1 || payload.year > 9999) return response(null, 400)
      const feed = feeds.find((item) => item.id === payload.feed_id)
      const created: Search = {
        id: "search-2",
        feed_id: payload.feed_id,
        feed_name: feed?.display_name ?? "Unknown",
        term: payload.term,
        year: payload.year,
        last_attempt_at: null,
        last_result: null,
        last_error: null,
      }
      searches = [...searches, created]
      return response(created, 201)
    }
    const searchMatch = path.match(/^\/api\/management\/searches\/([^/]+)(?:\/(results|discover))?$/)
    const manualMatch = path.match(/^\/api\/management\/searches\/([^/]+)\/months\/(\d+)\/manual-url$/)
    if (manualMatch) {
      const [, id, monthNumber] = manualMatch
      if (!searches.some((search) => search.id === id)) return response(null, 404)
      const month = results.months.find((item) => item.month === Number(monthNumber))
      if (month && method === "PUT") {
        month.manual_thread_url = (JSON.parse(String(init?.body)) as { url: string }).url
      }
      if (month && method === "DELETE") month.manual_thread_url = null
      return response(null, 204)
    }
    if (searchMatch) {
      const [, id, action] = searchMatch
      const target = searches.find((search) => search.id === id)
      if (!target) return response(null, 404)
      if (action === "results" && method === "GET") {
        return response({
          ...results,
          search: target,
          months: results.months.map((month) => ({
            ...month,
            source_linked: target.year === 2026 && month.source_linked,
          })),
        })
      }
      if (action === "discover" && method === "POST") {
        target.last_result = "success"
        target.last_attempt_at = "2026-11-29T11:00:00Z"
        return response({ discovered_threads: 2, search: target })
      }
      if (!action && method === "PUT") {
        const payload = JSON.parse(String(init?.body)) as { feed_id: string; term: string; year: number }
        target.feed_id = payload.feed_id
        target.term = payload.term
        target.year = payload.year
        return response(target)
      }
      if (!action && method === "DELETE") {
        searches = searches.filter((search) => search.id !== id)
        return response(null, 204)
      }
    }
    if (path === "/api/management/settings/forum-discovery" && method === "GET") {
      return response({ interval_seconds: interval })
    }
    if (path === "/api/management/settings/forum-discovery" && method === "PUT") {
      if (failIntervalSave) return response(null, 500)
      const payload = JSON.parse(String(init?.body)) as { interval_seconds: number }
      if (payload.interval_seconds < 60) return response(null, 400)
      interval = payload.interval_seconds
      return response({ interval_seconds: interval })
    }
    return response(null, 404)
  })
  vi.stubGlobal("fetch", fetchMock)
  return {
    fetchMock,
    failNextIntervalSave: () => { failIntervalSave = true },
  }
}

describe("search management", () => {
  beforeEach(() => {
    vi.restoreAllMocks()
  })

  it("requires a feed, term, and valid year and reports association conflicts", async () => {
    const { fetchMock } = installApi()
    const user = userEvent.setup()
    render(<SearchManagement feeds={feeds} />)
    await screen.findByRole("heading", { name: "Searches" })

    const yearField = screen.getByLabelText(/^Year/)
    const feedField = screen.getByLabelText("Available feed")
    const termField = screen.getByLabelText(/^Search term/)
    expect(yearField.compareDocumentPosition(feedField) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(feedField.compareDocumentPosition(termField) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    await user.clear(yearField)
    await user.type(yearField, "2026")
    expect(within(feedField).queryByRole("option", { name: "Ada Lovelace" })).not.toBeInTheDocument()
    await user.clear(yearField)
    await user.type(yearField, "2027")
    expect(within(feedField).getByRole("option", { name: "Ada Lovelace" })).toBeInTheDocument()
    expect(within(feedField).queryByRole("option", { name: "Archived Author (archived)" })).not.toBeInTheDocument()

    await user.click(screen.getByRole("button", { name: "Create search" }))
    expect(await screen.findByText("Choose a feed for this search.")).toBeInTheDocument()

    await user.selectOptions(feedField, "feed-2")
    await user.click(screen.getByRole("button", { name: "Create search" }))
    expect(await screen.findByText("Enter a search term.")).toBeInTheDocument()

    await user.type(screen.getByLabelText(/^Search term/), "taken")
    await user.click(screen.getByRole("button", { name: "Create search" }))
    expect(await screen.findByText("This feed already has a search for that year.")).toBeInTheDocument()

    const createCalls = fetchMock.mock.calls.filter(([path, init]) =>
      String(path) === "/api/management/searches" && init?.method === "POST")
    expect(createCalls).toHaveLength(1)
  })

  it("keeps the current archived feed selectable while editing", async () => {
    installApi()
    const user = userEvent.setup()
    const archivedFeeds = feeds.map((feed) => feed.id === "feed-1" ? { ...feed, active: false } : feed)
    render(<SearchManagement feeds={archivedFeeds} />)
    await screen.findByRole("heading", { name: "Searches" })

    await user.click(screen.getByRole("button", { name: "Edit" }))
    expect(await screen.findByRole("heading", { name: "Edit search" })).toBeInTheDocument()
    const feedField = screen.getByLabelText("Available feed")
    expect(feedField).toHaveValue("feed-1")
    expect(within(feedField).getByRole("option", { name: "Ada Lovelace (archived)" })).toBeInTheDocument()
  })

  it("shows all 12 months, threads, empty states, and cloud-folder status in a table", async () => {
    installApi()
    render(<SearchManagement feeds={feeds} />)

    expect(await screen.findByText(/Last checked .* · succeeded/)).toBeInTheDocument()
    const table = await screen.findByRole("table")
    expect(within(table).getAllByRole("row")).toHaveLength(13)
    const decemberRow = within(table).getByRole("row", { name: /December/ })
    expect(within(decemberRow).getByText("2 matching threads")).toBeInTheDocument()
    expect(within(decemberRow).getByRole("link", { name: /Зима/ })).toHaveAttribute(
      "href",
      "https://forum.example/threads/zima.101/",
    )
    expect(within(decemberRow).getByRole("link", { name: /Второй декабрь/ })).toBeInTheDocument()

    const marchRow = within(table).getByRole("row", { name: /March/ })
    expect(within(marchRow).getByRole("link", { name: /Весна/ })).toBeInTheDocument()
    expect(within(marchRow).getByRole("link", { name: "Manual thread URL" })).toHaveAttribute("href", "https://hq017.skladchik.org/threads/march-manual.30/")
    expect(within(marchRow).getByText("Linked")).toBeInTheDocument()

    const januaryRow = within(table).getByRole("row", { name: /January/ })
    expect(within(januaryRow).getByText("Not linked")).toBeInTheDocument()
    expect(within(januaryRow).queryByText("No discovered threads")).not.toBeInTheDocument()
    expect(within(januaryRow).getByRole("link", { name: "Manual thread URL" })).toHaveAttribute("href", "https://hq017.skladchik.org/threads/january.10/")
    expect(within(table).getAllByText("No discovered threads")).toHaveLength(9)
  })

  it("allows saving, updating, and removing a month-specific manual thread URL", async () => {
    const { fetchMock } = installApi()
    const user = userEvent.setup()
    render(<SearchManagement feeds={feeds} />)
    const table = await screen.findByRole("table")
    const row = within(table).getByRole("row", { name: /February/ })
    const input = within(row).getByLabelText("Manual thread URL for February")
    await user.type(input, "https://hq017.skladchik.org/threads/february.22/")
    await user.click(within(row).getByRole("button", { name: "Save February URL" }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/searches/search-1/months/2/manual-url",
      expect.objectContaining({ method: "PUT", body: JSON.stringify({ url: "https://hq017.skladchik.org/threads/february.22/" }) }),
    ))

    const savedInput = within(row).getByLabelText("Manual thread URL for February")
    await user.clear(savedInput)
    await user.type(savedInput, "https://hq017.skladchik.org/threads/february-updated.23/")
    await user.click(within(row).getByRole("button", { name: "Update February URL" }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/searches/search-1/months/2/manual-url",
      expect.objectContaining({ method: "PUT", body: JSON.stringify({ url: "https://hq017.skladchik.org/threads/february-updated.23/" }) }),
    ))

    await user.click(within(row).getByRole("button", { name: "Remove February URL" }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/searches/search-1/months/2/manual-url",
      expect.objectContaining({ method: "DELETE" }),
    ))
    await waitFor(() => expect(within(row).getByLabelText("Manual thread URL for February")).toHaveValue(""))
  })

  it("saves the global interval and reports invalid and failed saves", async () => {
    const { fetchMock, failNextIntervalSave } = installApi()
    const user = userEvent.setup()
    render(<SearchManagement feeds={feeds} />)
    await screen.findByRole("heading", { name: "Searches" })

    const interval = screen.getByLabelText("Run every")
    expect(interval).toHaveValue(3600)
    expect(screen.getByText("Shared by every saved search · 60 seconds to 7 days")).toBeInTheDocument()
    expect(screen.getByText("seconds")).toBeInTheDocument()
    await user.clear(interval)
    await user.type(interval, "120")
    await user.click(screen.getByRole("button", { name: "Save schedule" }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/settings/forum-discovery",
      expect.objectContaining({ method: "PUT", body: JSON.stringify({ interval_seconds: 120 }) }),
    ))

    await user.clear(interval)
    await user.type(interval, "30")
    await user.click(screen.getByRole("button", { name: "Save schedule" }))
    expect(await screen.findByText("Enter an interval between 60 and 604800 seconds.")).toBeInTheDocument()

    await user.clear(interval)
    await user.type(interval, "604801")
    await user.click(screen.getByRole("button", { name: "Save schedule" }))
    expect(await screen.findByText("Enter an interval between 60 and 604800 seconds.")).toBeInTheDocument()

    failNextIntervalSave()
    await user.clear(interval)
    await user.type(interval, "600")
    await user.click(screen.getByRole("button", { name: "Save schedule" }))
    expect(await screen.findByText("Kpapers could not complete that request. Try again shortly.")).toBeInTheDocument()
  })

  it("runs discovery for the selected search and keeps the feed list intact", async () => {
    const { fetchMock } = installApi()
    const user = userEvent.setup()
    render(<SearchManagement feeds={feeds} />)
    await screen.findByRole("heading", { name: "Searches" })

    const year = screen.getByLabelText(/^Year/)
    await user.clear(year)
    await user.type(year, "2026")

    await user.click(screen.getByRole("button", { name: /Check now/ }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/searches/search-1/discover",
      expect.objectContaining({ method: "POST" }),
    ))
    expect(screen.getByRole("option", { name: "Grace Hopper" })).toBeInTheDocument()
    expect(screen.queryByRole("option", { name: "Ada Lovelace" })).not.toBeInTheDocument()
  })

  it("allows a feed to have distinct searches for different years", async () => {
    const { fetchMock } = installApi()
    const user = userEvent.setup()
    render(<SearchManagement feeds={feeds} />)
    await screen.findByRole("heading", { name: "Searches" })
    const year = screen.getByLabelText(/^Year/)
    await user.clear(year)
    await user.type(year, "2027")
    await user.selectOptions(screen.getByLabelText("Available feed"), "feed-1")
    await user.type(screen.getByLabelText(/^Search term/), "средство 2027")
    await user.click(screen.getByRole("button", { name: "Create search" }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/searches",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ feed_id: "feed-1", term: "средство 2027", year: 2027 }) }),
    ))
    expect(await screen.findByLabelText("Selected feed Ada Lovelace, year 2027")).toBeInTheDocument()
    expect(within(screen.getByRole("table")).getAllByRole("row")).toHaveLength(13)
  })
})
