import { useCallback, useEffect, useMemo, useState } from "react"
import { BookOpenText, CheckCircle2, ChevronDown, Command, Files, LayoutDashboard, LogOut, Menu, PanelLeftClose, PanelLeftOpen, Plus, Rss, Search as SearchIcon, Settings as SettingsIcon, ShieldCheck } from "lucide-react"
import { BrowserRouter, Link, useLocation, useNavigate } from "react-router-dom"
import type { OverviewSummary, ReviewQueueMode } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet"
import { Toaster } from "@/components/ui/sonner"
import { CreateFeed, FeedManagement } from "@/components/feeds/FeedManagement"
import { PdfReview } from "@/components/documents/PdfReview"
import { SearchManagement } from "@/components/searches/SearchManagement"
import { ProxySettingsPage } from "@/components/settings/ProxySettings"
import { cn } from "@/lib/utils"
import { Skeleton } from "@/components/ui/skeleton"
import { toast } from "sonner"
import { feedPath, reviewPath, routeFromPath, sectionPath, storedSidebarState, storeSidebarState, type ReviewSelection, type Section } from "@/lib/routing"

import { useOperatorSession } from "@/lib/use-operator-session"
import { useOverviewSummary } from "@/lib/use-overview-summary"

export type { Section } from "@/lib/routing"

const navItems: { label: Section; description: string; icon: typeof LayoutDashboard }[] = [
  { label: "Overview", description: "Workspace summary", icon: LayoutDashboard },
  { label: "Feeds", description: "Authors and sources", icon: Files },
  { label: "Searches", description: "Forum thread tracking", icon: SearchIcon },
  { label: "PDF review", description: "Publication decisions", icon: BookOpenText },
  { label: "Settings", description: "Fetch proxy", icon: SettingsIcon },
]

function Brand({ compact = false }: { compact?: boolean }) {
  return (
    <div className="flex items-center gap-3">
      <div className="flex size-9 items-center justify-center rounded-lg bg-brand text-primary-foreground">
        <Command aria-hidden="true" className="size-4" strokeWidth={2.4} />
      </div>
      {!compact && <div className="leading-tight">
        <div className="font-semibold tracking-tight">Kpapers</div>

      </div>}
    </div>
  )
}

export function SignInPanel({ onSubmit, error, pending }: {
  onSubmit: (username: string, password: string) => Promise<void>
  error: string | null
  pending: boolean
}) {
  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    await onSubmit(String(data.get("username") ?? ""), String(data.get("password") ?? ""))
  }

  return (
    <main className="flex min-h-svh items-center justify-center bg-muted/40 px-4 py-10">
      <div className="w-full max-w-[420px]">
        <div className="mb-8 flex justify-center"><Brand /></div>
        <Card className="border-border/80 shadow-lg shadow-black/[0.03]">
          <CardHeader className="gap-2 px-7 pt-7">
            <h1 className="text-xl font-semibold tracking-tight">Welcome back</h1>
            <CardDescription>Sign in to manage author feeds and source folders.</CardDescription>
          </CardHeader>
          <CardContent className="px-7 pb-7">
            <form className="flex flex-col gap-5" onSubmit={submit}>
              <div className="flex flex-col gap-2">
                <Label htmlFor="username">Username</Label>
                <Input id="username" name="username" autoComplete="username" autoCapitalize="none" required autoFocus />
              </div>
              <div className="flex flex-col gap-2">
                <div className="flex items-center justify-between">
                  <Label htmlFor="password">Password</Label>
                  <span className="text-xs text-muted-foreground">Operator access</span>
                </div>
                <Input id="password" name="password" type="password" autoComplete="current-password" required />
              </div>
              {error && <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 px-3 py-2.5 text-sm text-destructive">{error}</p>}
              <Button className="w-full" size="lg" type="submit" disabled={pending}>
                {pending ? "Signing in…" : "Sign in"}
              </Button>
            </form>
          </CardContent>
        </Card>
        <p className="mt-6 flex items-center justify-center gap-2 text-xs text-muted-foreground">
          <ShieldCheck aria-hidden="true" className="size-3.5" /> Your operator session is protected.
        </p>
      </div>
    </main>
  )
}

function Navigation({ section, onNavigate, onSelect, collapsed = false }: {
  section: Section
  onNavigate: (section: Section) => void
  onSelect?: () => void
  collapsed?: boolean
}) {
  return (
    <nav aria-label="Primary navigation" className="flex flex-col gap-1">
      <p className={`px-3 pb-2 pt-1 text-[11px] font-semibold uppercase tracking-[0.12em] text-muted-foreground ${collapsed ? "sr-only" : ""}`}>Workspace</p>
      {navItems.map(({ label, description, icon: Icon }) => (
        <button
          key={label}
          aria-current={section === label ? "page" : undefined}
          aria-label={`${label} — ${description}`}
          className={cn("flex w-full items-center rounded-lg py-2.5 text-sm transition-colors", collapsed ? "justify-center px-2" : "gap-3 px-3 text-left", section === label ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground")}
          title={collapsed ? label : undefined}
          onClick={() => { onNavigate(label); onSelect?.() }}
          type="button"
        >
          <Icon aria-hidden="true" className={`size-4 ${section === label ? "text-primary" : ""}`} />
          <span className={collapsed ? "sr-only" : ""}>{label}</span>
          {!collapsed && label === "Feeds" && <ChevronDown aria-hidden="true" className="ml-auto size-3.5 -rotate-90 opacity-40" />}
        </button>
      ))}
    </nav>
  )
}

export function DashboardShell({ children, onLogout, section, onSectionChange, breadcrumb }: {
  children: React.ReactNode
  onLogout: () => void
  breadcrumb?: React.ReactNode
  feedCount?: number
  section: Section
  onSectionChange: (section: Section) => void
}) {
  const [menuOpen, setMenuOpen] = useState(false)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(storedSidebarState)

  useEffect(() => {
    storeSidebarState(sidebarCollapsed)
  }, [sidebarCollapsed])

  return (
    <div className="min-h-svh bg-background text-foreground">
      <div className="flex min-h-svh">
        <aside className={`hidden shrink-0 flex-col border-r bg-card py-5 transition-[width] md:flex ${sidebarCollapsed ? "w-[72px] px-2" : "w-[240px] px-4"}`}>
          <div className={`flex items-start pb-8 ${sidebarCollapsed ? "flex-col items-center gap-3" : "justify-between gap-2 px-2"}`}>
            <Link aria-label="Kpapers overview" to="/manage/"><Brand compact={sidebarCollapsed} /></Link>
            <Button aria-expanded={!sidebarCollapsed} aria-label={sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"} onClick={() => setSidebarCollapsed((collapsed) => !collapsed)} size="icon" title={sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"} variant="ghost">
              {sidebarCollapsed ? <PanelLeftOpen aria-hidden="true" /> : <PanelLeftClose aria-hidden="true" />}
            </Button>
          </div>
          <Navigation collapsed={sidebarCollapsed} section={section} onNavigate={onSectionChange} />

        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="sticky top-0 z-20 flex h-16 items-center justify-between border-b bg-card/95 px-4 backdrop-blur supports-backdrop-filter:bg-card/80 sm:px-6 lg:px-8">
            <div className="flex min-w-0 flex-1 items-center gap-3">
              <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
                <SheetTrigger asChild>
                  <Button aria-label="Open navigation" className="md:hidden" size="icon" variant="ghost"><Menu aria-hidden="true" /></Button>
                </SheetTrigger>
                <SheetContent className="w-[280px] max-w-[85vw] p-4" side="left">
                  <SheetHeader className="px-2 pb-5"><SheetTitle><Link aria-label="Kpapers overview" to="/manage/" onClick={() => setMenuOpen(false)}><Brand /></Link></SheetTitle></SheetHeader>
                  <Navigation section={section} onNavigate={onSectionChange} onSelect={() => setMenuOpen(false)} />
                </SheetContent>
              </Sheet>
              <div className="flex min-w-0 items-center gap-2 overflow-hidden text-sm text-muted-foreground">
                <span className="hidden sm:inline">Workspace</span><span className="hidden text-border sm:inline">/</span>
                <span className="font-medium text-foreground">{section}</span>{breadcrumb}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <div className="hidden items-center gap-2 rounded-lg border bg-background px-2.5 py-1.5 sm:flex">
                <div className="flex size-6 items-center justify-center rounded-full bg-primary/10 text-[10px] font-semibold text-primary">OP</div>
                <span className="text-xs font-medium">Operator</span>
              </div>
              <Button aria-label="Sign out" onClick={onLogout} size="sm" variant="ghost"><LogOut aria-hidden="true" /> <span className="hidden sm:inline">Sign out</span></Button>
            </div>
          </header>
          <main aria-live="polite" className="mx-auto w-full max-w-[1200px] flex-1 px-4 py-7 sm:px-6 sm:py-8 lg:px-8">
            {children}
          </main>
        </div>
      </div>
    </div>
  )
}

function Overview({ feedCount, onNavigate, onCreate, onReviewQueue, summary, summaryLoading, summaryError }: {
  feedCount: number
  onNavigate: (section: Section) => void
  onCreate: () => void
  onReviewQueue: () => void
  summary: OverviewSummary | null
  summaryLoading: boolean
  summaryError: string | null
}) {
  const unavailable = Boolean(summaryError) || !summary
  const reviewCount = summary?.needs_review_count
  const metrics = [
    { label: "Active feeds", value: feedCount, icon: Rss, description: "Author channels available to subscribers" },
    { label: "Source folders", value: summary?.source_folder_count, icon: Files, description: "Configured source folders for active feeds", testId: "source-folder-count" },
    { label: "Needs review", value: reviewCount, icon: BookOpenText, description: "PDFs with incomplete or failed classification processing", testId: "needs-review-count" },
  ]
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div><h1>Overview</h1><p className="mt-2 max-w-xl text-sm text-muted-foreground">Manage your feeds, source folders, and documents from one place.</p></div>
        <Button onClick={onCreate}><Plus aria-hidden="true" data-icon="inline-start" />Create feed</Button>
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {metrics.map(({ label, value, icon: Icon, description, testId }, index) => <Card key={label} className={cn("min-h-[140px] gap-3 [--card-spacing:--spacing(4)] sm:[--card-spacing:--spacing(4)]", index === 2 && "sm:col-span-2 lg:col-span-1")}>
          <CardHeader className="flex flex-row items-start justify-between gap-3"><CardDescription>{label}</CardDescription><Icon aria-hidden="true" className="size-4 text-muted-foreground" /></CardHeader>
          <CardContent className="flex flex-col gap-2"><div className="text-[30px] font-semibold leading-9 tabular-nums" data-testid={testId}>
            {index !== 0 && summaryLoading ? <><span className="sr-only">Loading…</span><Skeleton className="h-9 w-16" /></> : index !== 0 && unavailable ? <span className="text-base">Unavailable</span> : value?.toLocaleString()}
          </div><p className="text-xs text-muted-foreground">{description}</p></CardContent>
        </Card>)}
      </div>
      <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <Card>
          <CardHeader><CardTitle>{feedCount ? "Publishing workflow" : "Get started"}</CardTitle><CardDescription>{feedCount ? "Keep your publishing workspace moving." : "Create your first author feed, then connect its source folders."}</CardDescription></CardHeader>
          <CardContent className="flex flex-col gap-3">
            {feedCount === 0 && <Button className="self-start" onClick={onCreate}><Plus aria-hidden="true" data-icon="inline-start" />Create your first feed</Button>}
            {[
              { title: "Manage feeds", body: "View author channels and feed details.", section: "Feeds" as Section, icon: Rss },
              { title: "Connect source folders", body: "Add years and link folders containing PDFs.", section: "Feeds" as Section, icon: Files },
              { title: "Review PDFs", body: "Choose which documents appear in your feeds.", section: "PDF review" as Section, icon: BookOpenText },
            ].map(({title, body, section, icon: Icon}) => <Button className="h-auto min-h-16 w-full justify-start gap-3 whitespace-normal px-3 py-3 text-left" key={title} onClick={() => onNavigate(section)} variant="ghost">
              <Icon aria-hidden="true" data-icon="inline-start" /><span className="min-w-0 flex-1"><span className="block">{title}</span><span className="mt-1 block text-sm font-normal text-muted-foreground">{body}</span></span><ChevronDown aria-hidden="true" data-icon="inline-end" className="-rotate-90" />
            </Button>)}
          </CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle>Review queue</CardTitle><CardDescription>Documents needing your attention.</CardDescription></CardHeader>
          <CardContent className="flex flex-col items-start gap-4">
            {summaryLoading ? <div role="status" className="flex w-full flex-col gap-3"><span className="sr-only">Loading review queue…</span><Skeleton className="h-5 w-4/5" /><Skeleton className="h-4 w-3/5" /></div>
              : unavailable ? <p role="status" className="text-sm text-muted-foreground">Review queue unavailable. Try reloading the page.</p>
              : reviewCount === 0 ? <div className="flex items-start gap-2 text-success"><CheckCircle2 aria-hidden="true" className="mt-0.5 size-5 shrink-0" /><div><p className="text-sm font-medium">No documents need attention</p><p className="mt-1 text-xs text-muted-foreground">The review queue is empty.</p></div></div>
              : <p className="text-sm font-medium">{reviewCount} {reviewCount === 1 ? "document needs" : "documents need"} attention</p>}
            <Button onClick={reviewCount && reviewCount > 0 ? onReviewQueue : () => onNavigate("PDF review")} variant="outline">{reviewCount && reviewCount > 0 ? "Open Needs review" : "Open PDF review"}</Button>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}

function AppContent() {
  const navigate = useNavigate()
  const location = useLocation()
  const { session, authError, loginPending, feeds, setFeeds, signIn, signOut } =
    useOperatorSession(() => navigate("/manage/", { replace: true }))
  const route = useMemo(() => routeFromPath(location.pathname, location.search), [location.pathname, location.search])
  const section = route?.section ?? "Overview"
  const { summary, summaryLoading, summaryError } = useOverviewSummary(session === "signed-in" && section === "Overview")
  const reviewSelection = route?.reviewSelection ?? null
  const reviewQueueMode = route?.reviewQueueMode ?? null
  const requestedFeedId = route?.feedId ?? reviewSelection?.feedId
  const updateReviewSelection = useCallback((selection: ReviewSelection | null) => {
    navigate(selection ? reviewPath(selection) : "/manage/pdf-review")
  }, [navigate])
  const updateReviewQueue = useCallback((mode: ReviewQueueMode | null) => {
    navigate(mode ? `/manage/pdf-review?queue=${mode}` : "/manage/pdf-review")
  }, [navigate])
  const handleInvalidReviewSelection = useCallback(() => {
    navigate("/manage/pdf-review", { replace: true })
  }, [navigate])

  useEffect(() => {
    if (location.pathname === "/" || location.pathname === "/manage") navigate("/manage/", { replace: true })
  }, [location.pathname, navigate])

  useEffect(() => {
    if (!route) {
      toast.error("That dashboard page could not be found.")
      navigate("/manage/", { replace: true })
    }
  }, [navigate, route])

  useEffect(() => {
    if (session !== "signed-in" || !requestedFeedId) return
    if (feeds.some((feed) => feed.id === requestedFeedId)) return
    toast.error("That feed is no longer available.")
    navigate(section === "PDF review" ? "/manage/pdf-review" : "/manage/feeds", { replace: true })
  }, [feeds, navigate, requestedFeedId, section, session])

  if (session === "checking") return <div aria-label="Loading workspace" className="flex min-h-svh items-center justify-center bg-muted/30"><div className="flex items-center gap-3 text-sm text-muted-foreground"><span className="size-4 animate-spin rounded-full border-2 border-muted-foreground/30 border-t-primary" />Loading your workspace…</div></div>

  if (!route) return null

  return (
    <>
      <Toaster position="top-right" />
      {session === "signed-out"
        ? <SignInPanel error={authError} onSubmit={signIn} pending={loginPending} />
        : <DashboardShell breadcrumb={section === "Feeds" && (route.creating || route.feedId) ? <><span aria-hidden="true">/</span><span className="max-w-40 truncate">{route.creating ? "Create a feed" : feeds.find((feed) => feed.id === route.feedId)?.display_name}</span></> : undefined} feedCount={feeds.filter((feed) => feed.active).length} onLogout={() => void signOut()} onSectionChange={(nextSection) => navigate(sectionPath(nextSection))} section={section}>
          {section === "Overview"
            ? <Overview onCreate={() => navigate("/manage/feeds/new")} feedCount={feeds.filter((feed) => feed.active).length} onNavigate={(nextSection) => navigate(sectionPath(nextSection))} onReviewQueue={() => navigate("/manage/pdf-review?queue=needs-review")} summary={summary} summaryLoading={summaryLoading} summaryError={summaryError} />
            : section === "Feeds"
              ? route.creating
                ? <CreateFeed onCancel={() => navigate("/manage/feeds")} onCreated={(feed) => { setFeeds((current) => [...current, feed]); navigate(feedPath(feed.id)) }} />
                : <FeedManagement onCreate={() => navigate("/manage/feeds/new")} feeds={feeds} onFeedsChange={setFeeds} onReviewMonth={(month) => navigate(reviewPath({ feedId: month.feed_id, year: month.year, monthId: month.id }))} onSelectFeed={(feedId) => navigate(feedPath(feedId))} selectedFeedId={route.feedId ?? null} />
              : section === "PDF review"
                ? <PdfReview feeds={feeds} initialQueueMode={reviewQueueMode} initialSelection={reviewSelection} key={location.pathname} onInvalidSelection={handleInvalidReviewSelection} onQueueModeChange={updateReviewQueue} onSelectionChange={updateReviewSelection} />
                : section === "Searches"
                  ? <SearchManagement feeds={feeds} />
                  : <ProxySettingsPage />}
        </DashboardShell>}
    </>
  )
}

export default function App() {
  return <BrowserRouter><AppContent /></BrowserRouter>
}
