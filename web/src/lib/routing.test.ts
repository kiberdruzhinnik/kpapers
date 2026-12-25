import { describe, expect, it } from "vitest"
import { feedPath, reviewPath, routeFromPath, sectionPath, storedSidebarState, storeSidebarState } from "./routing"

describe("dashboard routes", () => {
  it.each([
    ["/", "Overview"],
    ["/manage", "Overview"],
    ["/manage/", "Overview"],
    ["/manage/feeds", "Feeds"],
    ["/manage/searches", "Searches"],
    ["/manage/settings", "Settings"],
    ["/manage/pdf-review", "PDF review"],
  ])("maps %s to %s", (path, section) => {
    expect(routeFromPath(path)).toMatchObject({ section })
  })

  it("round-trips encoded feed and review selections", () => {
    const selection = { feedId: "feed/a", year: 2026, monthId: "april#1" }
    expect(routeFromPath(feedPath(selection.feedId))).toEqual({ section: "Feeds", feedId: selection.feedId })
    expect(routeFromPath(reviewPath(selection))).toEqual({ section: "PDF review", reviewSelection: selection })
    expect(feedPath(null)).toBe(sectionPath("Feeds"))
    expect(routeFromPath("/manage/feeds/new")).toEqual({ section: "Feeds", creating: true })
  })

  it("only accepts supported review queues", () => {
    const path = sectionPath("PDF review")
    expect(routeFromPath(path, "?queue=archived")?.reviewQueueMode).toBe("archived")
    expect(routeFromPath(path, "?queue=needs-review")?.reviewQueueMode).toBe("needs-review")
    expect(routeFromPath(path, "?queue=unknown")?.reviewQueueMode).toBeUndefined()
  })

  it.each([
    "/unknown",
    "/manage/feeds/id/extra",
    "/manage/feeds/%ZZ",
    "/manage/pdf-review/feed/0",
    "/manage/pdf-review/feed/10000",
    "/manage/pdf-review/feed/no-year",
    "/manage/pdf-review/feed/2026/%ZZ",
  ])("rejects %s", (path) => {
    expect(routeFromPath(path)).toBeNull()
  })

  it("round-trips the sidebar preference", () => {
    const previous = storedSidebarState()
    try {
      storeSidebarState(true)
      expect(storedSidebarState()).toBe(true)
      storeSidebarState(false)
      expect(storedSidebarState()).toBe(false)
    } finally {
      storeSidebarState(previous)
    }
  })
})
