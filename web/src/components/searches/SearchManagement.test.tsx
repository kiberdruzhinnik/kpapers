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
  return Array.from({ length: 12 }, (_, index) => ({ month: index + 1, threads: [] }))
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
    if (searchMatch) {
      const [, id, action] = searchMatch
      const target = searches.find((search) => search.id === id)
      if (!target) return response(null, 404)
      if (action === "results" && method === "GET") {
        return response({ ...results, search: target })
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

    await user.click(screen.getByRole("button", { name: "Create search" }))
    expect(await screen.findByText("Choose a feed for this search.")).toBeInTheDocument()

    await user.selectOptions(screen.getByLabelText("Feed"), "feed-2")
    await user.click(screen.getByRole("button", { name: "Create search" }))
    expect(await screen.findByText("Enter a search term.")).toBeInTheDocument()

    await user.type(screen.getByLabelText("Search term"), "taken")
    await user.click(screen.getByRole("button", { name: "Create search" }))
    expect(await screen.findByText("That feed already has a search. Choose a different feed.")).toBeInTheDocument()

    const createCalls = fetchMock.mock.calls.filter(([path, init]) =>
      String(path) === "/api/management/searches" && init?.method === "POST")
    expect(createCalls).toHaveLength(1)
  })

  it("shows multiple threads, empty months, and the latest discovery status", async () => {
    installApi()
    render(<SearchManagement feeds={feeds} />)

    expect(await screen.findByText(/Last checked .* · succeeded/)).toBeInTheDocument()
    const decemberHeading = await screen.findByText("December")
    const decemberCard = decemberHeading.closest("[data-slot=card]") as HTMLElement
    expect(within(decemberCard).getByText("2 matching threads")).toBeInTheDocument()
    expect(within(decemberCard).getByRole("link", { name: /Зима/ })).toHaveAttribute(
      "href",
      "https://forum.example/threads/zima.101/",
    )
    expect(within(decemberCard).getByRole("link", { name: /Второй декабрь/ })).toBeInTheDocument()

    const marchHeading = screen.getByText("March")
    const marchCard = marchHeading.closest("[data-slot=card]") as HTMLElement
    expect(within(marchCard).getByRole("link", { name: /Весна/ })).toBeInTheDocument()

    const januaryHeading = screen.getByText("January")
    const januaryCard = januaryHeading.closest("[data-slot=card]") as HTMLElement
    expect(within(januaryCard).getByText("No matching threads")).toBeInTheDocument()
    expect(within(januaryCard).getByText("No discovered thread for this month.")).toBeInTheDocument()
    expect(screen.getAllByText("No matching threads")).toHaveLength(10)
  })

  it("saves the global interval and reports invalid and failed saves", async () => {
    const { fetchMock, failNextIntervalSave } = installApi()
    const user = userEvent.setup()
    render(<SearchManagement feeds={feeds} />)
    await screen.findByRole("heading", { name: "Searches" })

    const interval = screen.getByLabelText("Interval (seconds)")
    expect(interval).toHaveValue(3600)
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

    await user.click(screen.getByRole("button", { name: /Check now/ }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith(
      "/api/management/searches/search-1/discover",
      expect.objectContaining({ method: "POST" }),
    ))
    expect(screen.getByRole("option", { name: "Grace Hopper" })).toBeInTheDocument()
    expect(screen.queryByRole("option", { name: "Ada Lovelace" })).not.toBeInTheDocument()
  })
})
