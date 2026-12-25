import type { ReviewQueueMode } from "@/lib/api"

export type Section = "Overview" | "Feeds" | "Searches" | "PDF review" | "Settings"
const SIDEBAR_STORAGE_KEY = "kpapers.sidebar.collapsed.v1"

export type ReviewSelection = { feedId: string; year?: number; monthId?: string }
type DashboardRoute = { creating?: boolean; section: Section; feedId?: string; reviewSelection?: ReviewSelection; reviewQueueMode?: ReviewQueueMode } | null

export function routeFromPath(pathname: string, search = ""): DashboardRoute {
  if (["/", "/manage", "/manage/"].includes(pathname)) return { section: "Overview" }
  if (pathname === "/manage/settings") return { section: "Settings" }
  if (pathname === "/manage/searches") return { section: "Searches" }
  if (pathname === "/manage/feeds/new") return { section: "Feeds", creating: true }
  if (pathname === "/manage/feeds") return { section: "Feeds" }
  if (pathname === "/manage/pdf-review") {
    const queue = new URLSearchParams(search).get("queue")
    const reviewQueueMode = queue === "needs-review" || queue === "archived" ? queue : undefined
    return { section: "PDF review", reviewQueueMode }
  }

  const feedMatch = pathname.match(/^\/manage\/feeds\/([^/]+)$/)
  if (feedMatch) {
    try { return { section: "Feeds", feedId: decodeURIComponent(feedMatch[1]) } } catch { return null }
  }

  const reviewMatch = pathname.match(/^\/manage\/pdf-review\/([^/]+)(?:\/([^/]+)(?:\/([^/]+))?)?$/)
  if (reviewMatch) {
    const year = reviewMatch[2] === undefined ? undefined : Number(reviewMatch[2])
    if (year !== undefined && (!Number.isInteger(year) || year < 1 || year > 9999)) return null
    try {
      return {
        section: "PDF review",
        reviewSelection: {
          feedId: decodeURIComponent(reviewMatch[1]),
          ...(year === undefined ? {} : { year }),
          ...(reviewMatch[3] === undefined ? {} : { monthId: decodeURIComponent(reviewMatch[3]) }),
        },
      }
    } catch { return null }
  }

  return null
}

export function sectionPath(section: Section) {
  return section === "Overview" ? "/manage/" : section === "Feeds" ? "/manage/feeds" : section === "Searches" ? "/manage/searches" : section === "PDF review" ? "/manage/pdf-review" : "/manage/settings"
}

export function feedPath(feedId?: string | null) {
  return feedId ? `/manage/feeds/${encodeURIComponent(feedId)}` : sectionPath("Feeds")
}

export function storedSidebarState() {
  try { return window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === "collapsed" } catch { return false }
}

export function storeSidebarState(collapsed: boolean) {
  try {
    window.localStorage.setItem(SIDEBAR_STORAGE_KEY, collapsed ? "collapsed" : "expanded")
  } catch {
    // Storage may be unavailable in restricted browsers.
  }
}

export function reviewPath(selection: ReviewSelection) {
  const feedPath = `/manage/pdf-review/${encodeURIComponent(selection.feedId)}`
  if (selection.year === undefined) return feedPath
  if (selection.monthId === undefined) return `${feedPath}/${selection.year}`
  return `${feedPath}/${selection.year}/${encodeURIComponent(selection.monthId)}`
}
