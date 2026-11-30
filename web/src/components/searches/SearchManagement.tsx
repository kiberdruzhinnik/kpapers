import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { Clock3, Link2, Pencil, Plus, RefreshCw, Save, Search as SearchIcon, Trash2 } from "lucide-react"
import { toast } from "sonner"
import { api, type Feed, type Search, type SearchResults } from "@/lib/api"
import { formatLocalTimestamp } from "@/lib/datetime"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

const MONTH_NAMES = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
]
const MIN_INTERVAL_SECONDS = 60
const MAX_INTERVAL_SECONDS = 7 * 24 * 60 * 60

function messageFrom(error: unknown, fallback: string) {
  return error instanceof Error && error.message ? error.message : fallback
}

function statusLabel(search: Search) {
  if (search.last_result === null) return "Not checked yet"
  const checked = formatLocalTimestamp(search.last_attempt_at, "unknown time")
  return search.last_result === "success"
    ? `Last checked ${checked} · succeeded`
    : `Last checked ${checked} · failed`
}

export function SearchManagement({ feeds }: { feeds: Feed[] }) {
  const [searches, setSearches] = useState<Search[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [results, setResults] = useState<SearchResults | null>(null)
  const [resultsLoading, setResultsLoading] = useState(false)
  const [resultsError, setResultsError] = useState<string | null>(null)
  const [refreshToken, setRefreshToken] = useState(0)
  const [editing, setEditing] = useState<Search | null>(null)
  const [feedId, setFeedId] = useState("")
  const [term, setTerm] = useState("")
  const [year, setYear] = useState(String(new Date().getFullYear()))
  const [formError, setFormError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [intervalSeconds, setIntervalSeconds] = useState("3600")
  const [intervalError, setIntervalError] = useState<string | null>(null)
  const [intervalSaving, setIntervalSaving] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<Search | null>(null)
  const [discoveringId, setDiscoveringId] = useState<string | null>(null)
  const [manualUrlDrafts, setManualUrlDrafts] = useState<Record<number, string>>({})

  const load = useCallback(async () => {
    try {
      const [loadedSearches, settings] = await Promise.all([
        api.searches(),
        api.forumDiscoverySettings(),
      ])
      setSearches(loadedSearches)
      setIntervalSeconds(String(settings.interval_seconds))
      setLoadError(null)
      setSelectedId((current) => {
        if (current && loadedSearches.some((search) => search.id === current)) return current
        return loadedSearches[0]?.id ?? null
      })
    } catch (error) {
      setLoadError(messageFrom(error, "Search tracking could not be loaded."))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { void load() }, [load])

  useEffect(() => {
    if (!selectedId) {
      setResults(null)
      return
    }
    let mounted = true
    setResultsLoading(true)
    setResultsError(null)
    api.searchResults(selectedId).then((loaded) => {
      if (mounted) {
        setResults(loaded)
        setManualUrlDrafts(Object.fromEntries(loaded.months.map(({ month, manual_thread_url }) => [month, manual_thread_url ?? ""])))
      }
    }).catch((error) => {
      if (mounted) setResultsError(messageFrom(error, "Search results could not be loaded."))
    }).finally(() => {
      if (mounted) setResultsLoading(false)
    })
    return () => { mounted = false }
  }, [refreshToken, selectedId])

  const occupiedFeedYears = useMemo(
    () => new Set(searches.filter((search) => search.id !== editing?.id).map((search) => `${search.feed_id}:${search.year}`)),
    [editing?.id, searches],
  )
  const feedOptions = useMemo(
    () => feeds.filter((feed) => !occupiedFeedYears.has(`${feed.id}:${Number(year)}`) && (editing?.feed_id === feed.id || feed.active)),
    [editing?.feed_id, feeds, occupiedFeedYears, year],
  )
  const selectedSearch = searches.find((search) => search.id === selectedId) ?? null

  function resetForm() {
    setEditing(null)
    setFeedId("")
    setTerm("")
    setYear(String(new Date().getFullYear()))
    setFormError(null)
  }

  function beginEdit(search: Search) {
    setEditing(search)
    setFeedId(search.feed_id)
    setTerm(search.term)
    setYear(String(search.year))
    setFormError(null)
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const parsedYear = Number(year)
    if (!feedId) {
      setFormError("Choose a feed for this search.")
      return
    }
    if (!term.trim()) {
      setFormError("Enter a search term.")
      return
    }
    if (!Number.isInteger(parsedYear) || parsedYear < 1 || parsedYear > 9999) {
      setFormError("Enter a year between 1 and 9999.")
      return
    }
    if (searches.some((search) => search.id !== editing?.id && search.feed_id === feedId && search.year === parsedYear)) {
      setFormError("This feed already has a search for that year.")
      return
    }
    setSaving(true)
    setFormError(null)
    try {
      if (editing) {
        await api.updateSearch(editing.id, { feed_id: feedId, term: term.trim(), year: parsedYear })
        toast.success("Search updated")
      } else {
        const created = await api.createSearch({ feed_id: feedId, term: term.trim(), year: parsedYear })
        setSelectedId(created.id)
        toast.success("Search created")
      }
      resetForm()
      await load()
      setRefreshToken((token) => token + 1)
    } catch (error) {
      setFormError(messageFrom(error, "Could not save the search."))
    } finally {
      setSaving(false)
    }
  }

  async function saveInterval(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const parsed = Number(intervalSeconds)
    if (!Number.isInteger(parsed) || parsed < MIN_INTERVAL_SECONDS || parsed > MAX_INTERVAL_SECONDS) {
      setIntervalError(`Enter an interval between ${MIN_INTERVAL_SECONDS} and ${MAX_INTERVAL_SECONDS} seconds.`)
      return
    }
    setIntervalSaving(true)
    setIntervalError(null)
    try {
      const saved = await api.saveForumDiscoverySettings(parsed)
      setIntervalSeconds(String(saved.interval_seconds))
      toast.success("Discovery schedule saved")
    } catch (error) {
      setIntervalError(messageFrom(error, "Could not save the discovery schedule."))
    } finally {
      setIntervalSaving(false)
    }
  }

  async function runDiscovery(search: Search) {
    setDiscoveringId(search.id)
    try {
      const summary = await api.discoverSearch(search.id)
      toast.success(
        summary.discovered_threads === 1
          ? "Discovery found 1 matching thread"
          : `Discovery found ${summary.discovered_threads} matching threads`,
      )
      await load()
      setRefreshToken((token) => token + 1)
    } catch (error) {
      toast.error(messageFrom(error, "Discovery failed. Check the forum connection and try again."))
      await load()
      setRefreshToken((token) => token + 1)
    } finally {
      setDiscoveringId(null)
    }
  }

  async function removeSearch() {
    if (!pendingDelete) return
    const target = pendingDelete
    setPendingDelete(null)
    try {
      await api.deleteSearch(target.id)
      if (selectedId === target.id) setSelectedId(null)
      toast.success("Search removed")
      await load()
      setRefreshToken((token) => token + 1)
    } catch (error) {
      toast.error(messageFrom(error, "Could not remove the search."))
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b pb-5">
        <div>
          <p className="mb-1 text-sm font-medium text-primary">Forum discovery</p>
          <h1 className="text-2xl font-semibold tracking-tight sm:text-[28px]">Searches</h1>
          <p className="mt-2 max-w-2xl text-sm text-muted-foreground">
            Track matching forum threads by feed and year. Discovered links stay separate from cloud-folder sources.
          </p>
        </div>
        <Badge className="h-7 rounded-lg px-2.5 tabular-nums" variant="outline">
          {loading ? "Loading searches…" : loadError && searches.length === 0 ? "Count unavailable" : `${searches.length} ${searches.length === 1 ? "tracked search" : "tracked searches"}`}
        </Badge>
      </div>

      <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,1.5fr)_minmax(280px,0.8fr)]">
        <Card>
          <CardHeader className="gap-1 pb-2">
            <CardTitle>{editing ? "Edit search" : "Create a search"}</CardTitle>
            <CardDescription>
              One search per feed and year. Discovered matches reset when you change its feed, year, or term.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={submit}>
              <FieldGroup className="gap-3">
                <div className="rounded-xl border border-primary/20 bg-primary/[0.035] p-3">
                  <div className="mb-2 flex items-center gap-2">
                    <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-primary text-[10px] font-semibold text-primary-foreground">1</span>
                    <p className="text-sm font-semibold">Choose year, then available feed</p>
                  </div>
                  <div className="grid gap-3 sm:grid-cols-[120px_minmax(0,1fr)]">
                    <Field>
                      <FieldLabel htmlFor="search-year">Year <span className="text-destructive">*</span></FieldLabel>
                      <Input
                        className="h-9 bg-background text-center font-medium tabular-nums shadow-sm"
                        id="search-year"
                        max={9999}
                        min={1}
                        onChange={(event) => {
                          const nextYear = event.target.value
                          setYear(nextYear)
                          if (!feedId) return
                          const selectedFeed = feeds.find((feed) => feed.id === feedId)
                          const remainsAvailable = editing?.feed_id === feedId || (
                            selectedFeed?.active === true &&
                            !searches.some((search) => search.id !== editing?.id && search.feed_id === feedId && search.year === Number(nextYear))
                          )
                          if (!remainsAvailable) setFeedId("")
                        }}
                        type="number"
                        value={year}
                      />
                    </Field>
                    <Field data-invalid={Boolean(formError) && !feedId}>
                      <FieldLabel htmlFor="search-feed">Available feed <span className="text-destructive">*</span></FieldLabel>
                      <select
                        aria-label="Available feed"
                        className="h-9 w-full rounded-lg border border-input bg-background px-3 text-sm shadow-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 dark:bg-input/30"
                        disabled={feedOptions.length === 0}
                        id="search-feed"
                        onChange={(event) => setFeedId(event.target.value)}
                        value={feedId}
                      >
                        <option value="">{feedOptions.length ? "Select an available feed…" : "No feeds available for this year"}</option>
                        {feedOptions.map((feed) => (
                          <option key={feed.id} value={feed.id}>
                            {feed.display_name}{feed.active ? "" : " (archived)"}
                          </option>
                        ))}
                      </select>
                      <FieldDescription>
                        {feedOptions.length === 0
                          ? "No feeds are available to add for this year."
                          : `${feedOptions.length} ${feedOptions.length === 1 ? "feed" : "feeds"} available for ${year || "this year"}.`}
                      </FieldDescription>
                    </Field>
                  </div>
                </div>
                <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
                  <Field data-invalid={Boolean(formError) && !term.trim()}>
                    <FieldLabel htmlFor="search-term">Search term <span className="text-destructive">*</span></FieldLabel>
                    <Input
                      id="search-term"
                      onChange={(event) => setTerm(event.target.value)}
                      placeholder="Например, средство немассовой информации"
                      value={term}
                    />
                  </Field>
                  <div className="flex gap-2 sm:pb-0.5">
                    <Button disabled={saving || (feedOptions.length === 0 && !editing)} type="submit">
                      {editing ? <Pencil aria-hidden="true" data-icon="inline-start" /> : <Plus aria-hidden="true" data-icon="inline-start" />}
                      {saving ? "Saving…" : editing ? "Save changes" : "Create search"}
                    </Button>
                    {editing && <Button onClick={resetForm} type="button" variant="ghost">Cancel edit</Button>}
                  </div>
                </div>
                {formError && <FieldError>{formError}</FieldError>}
            </FieldGroup>
          </form>
          </CardContent>
        </Card>

        <Card className="border-primary/10 bg-gradient-to-br from-muted/35 to-background shadow-none">
          <CardHeader className="flex flex-row items-start gap-3 pb-3">
            <span className="mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
              <Clock3 aria-hidden="true" className="size-4" />
            </span>
            <div className="flex flex-col gap-1">
              <CardTitle>Discovery schedule</CardTitle>
              <CardDescription>One shared interval for all saved searches. Default: hourly.</CardDescription>
            </div>
          </CardHeader>
          <CardContent>
            <form className="flex flex-wrap items-end gap-2" noValidate onSubmit={saveInterval}>
              <Field className="min-w-36 flex-1">
                <FieldLabel htmlFor="discovery-interval">Run every</FieldLabel>
                <div className="flex overflow-hidden rounded-md border border-input bg-background shadow-xs focus-within:ring-2 focus-within:ring-ring/50">
                  <Input
                    aria-label="Run every"
                    className="h-10 rounded-none border-0 shadow-none focus-visible:ring-0"
                    id="discovery-interval"
                    max={MAX_INTERVAL_SECONDS}
                    min={MIN_INTERVAL_SECONDS}
                    onChange={(event) => setIntervalSeconds(event.target.value)}
                    type="number"
                    value={intervalSeconds}
                  />
                  <span className="flex shrink-0 items-center border-l bg-muted/50 px-3 text-sm text-muted-foreground">seconds</span>
                </div>
              </Field>
              <Button disabled={intervalSaving} type="submit" variant="outline">
                <Save aria-hidden="true" data-icon="inline-start" />
                {intervalSaving ? "Saving…" : "Save schedule"}
              </Button>
              {intervalError && <FieldError className="basis-full">{intervalError}</FieldError>}
            </form>
            <p className="mt-2 text-xs text-muted-foreground">Shared by every saved search · 60 seconds to 7 days</p>
          </CardContent>
        </Card>
      </div>

      {loadError && <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 px-3 py-2.5 text-sm text-destructive">{loadError}</p>}
      {loading && <p role="status" className="text-sm text-muted-foreground">Loading searches…</p>}

      {!loading && !loadError && searches.length === 0 && (
        <Card className="border-dashed bg-muted/20">
          <CardHeader>
            <CardTitle>No searches yet</CardTitle>
            <CardDescription>Create a search above to start tracking matching forum threads.</CardDescription>
          </CardHeader>
        </Card>
      )}

      {searches.length > 0 && (
        <div className="grid items-start gap-5 lg:grid-cols-[minmax(260px,0.72fr)_minmax(0,1.8fr)]">
          <section aria-labelledby="tracked-searches-heading" className="flex flex-col gap-2">
            <div className="flex items-center justify-between px-1 pb-1">
              <h2 className="text-sm font-semibold" id="tracked-searches-heading">Tracked searches</h2>
              <span className="text-xs tabular-nums text-muted-foreground">{searches.length}</span>
            </div>
            {[...searches].sort((a, b) => a.feed_name.localeCompare(b.feed_name) || a.year - b.year).map((search) => (
              <Card
                className={search.id === selectedId ? "border-primary/40 bg-accent/50 ring-1 ring-primary/10" : "transition-colors hover:bg-muted/40"}
                key={search.id}
              >
                <CardHeader className="gap-1.5">
                  <Button
                    aria-pressed={search.id === selectedId}
                    className="h-auto min-w-0 justify-between gap-2 p-0 text-left hover:bg-transparent"
                    onClick={() => setSelectedId(search.id)}
                    variant="ghost"
                  >
                    <span className="min-w-0 truncate text-sm font-semibold">{search.feed_name}</span>
                    <Badge variant={search.last_result === "success" ? "success" : search.last_result === "failure" ? "destructive" : "secondary"}>
                      {search.last_result === "success" ? "Succeeded" : search.last_result === "failure" ? "Failed" : "Not checked"}
                    </Badge>
                  </Button>
                  <CardDescription className="truncate">{search.term} <span aria-hidden="true">·</span> {search.year}</CardDescription>
                </CardHeader>
                <CardContent className="flex flex-wrap gap-1.5 pt-0">
                  <Button
                    disabled={discoveringId === search.id}
                    onClick={(event) => { event.stopPropagation(); void runDiscovery(search) }}
                    size="sm"
                    variant="outline"
                  >
                    <RefreshCw aria-hidden="true" data-icon="inline-start" />
                    {discoveringId === search.id ? "Checking…" : "Check now"}
                  </Button>
                  <Button onClick={(event) => { event.stopPropagation(); beginEdit(search) }} size="sm" variant="ghost">
                    <Pencil aria-hidden="true" data-icon="inline-start" />Edit
                  </Button>
                  <Button onClick={(event) => { event.stopPropagation(); setPendingDelete(search) }} size="sm" variant="ghost">
                    <Trash2 aria-hidden="true" data-icon="inline-start" />Remove
                  </Button>
                </CardContent>
              </Card>
            ))}
          </section>

          <section aria-label="Selected search results" className="flex min-w-0 flex-col gap-4">
            {selectedSearch && (
              <Card>
                <CardHeader className="gap-3 sm:flex-row sm:items-start sm:justify-between">
                  <div className="min-w-0">
                    <CardDescription className="mb-1 flex items-center gap-1.5 font-medium text-primary"><SearchIcon aria-hidden="true" className="size-3.5" />Selected search</CardDescription>
                    <CardTitle className="break-words text-lg">{selectedSearch.feed_name} <span className="text-muted-foreground">·</span> {selectedSearch.year}</CardTitle>
                    <CardDescription className="mt-1.5 break-words">Term “{selectedSearch.term}” <span aria-hidden="true">·</span> {statusLabel(selectedSearch)}</CardDescription>
                  </div>
                  <Badge className="shrink-0" variant={selectedSearch.last_result === "success" ? "success" : selectedSearch.last_result === "failure" ? "destructive" : "secondary"}>
                    {selectedSearch.last_result === "success" ? "Discovery succeeded" : selectedSearch.last_result === "failure" ? "Discovery failed" : "Awaiting first check"}
                  </Badge>
                </CardHeader>
                {selectedSearch.last_error && (
                  <CardContent>
                    <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 px-3 py-2 text-sm text-destructive">
                      {selectedSearch.last_error}
                    </p>
                  </CardContent>
                )}
              </Card>
            )}

            {resultsLoading && <p role="status" className="text-sm text-muted-foreground">Loading monthly results…</p>}
            {resultsError && <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 px-3 py-2.5 text-sm text-destructive">{resultsError}</p>}
            {!resultsLoading && results && (
              <div className="flex flex-col gap-3">
                <div className="flex flex-wrap items-end justify-between gap-2 px-1">
                  <div>
                    <h2 className="text-base font-semibold">Monthly results</h2>
                    <p className="mt-0.5 text-xs text-muted-foreground">{results.search.feed_name} · {results.search.year} · Matching threads and cloud folder status by month.</p>
                  </div>
                  <div aria-label={`Selected feed ${results.search.feed_name}, year ${results.search.year}`} className="flex flex-wrap gap-1.5">
                    <Badge variant="outline">{results.search.feed_name}</Badge>
                    <Badge className="tabular-nums" variant="secondary">Year {results.search.year}</Badge>
                  </div>
                </div>
                <div className="overflow-x-auto rounded-xl border bg-card">
                  <table className="w-full min-w-[760px] border-collapse text-sm">
                    <thead className="bg-muted/50 text-left text-xs font-medium uppercase tracking-wide text-muted-foreground">
                      <tr>
                        <th className="w-28 px-4 py-3" scope="col">Month</th>
                        <th className="min-w-[220px] px-4 py-3" scope="col">Discovered threads</th>
                        <th className="w-40 px-4 py-3" scope="col">Cloud folder</th>
                        <th className="min-w-[280px] px-4 py-3" scope="col">Manual thread URL</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y">
                      {results.months.map(({ month, threads, source_linked, manual_thread_url }) => (
                        <tr className="align-top" key={month}>
                          <th className="whitespace-nowrap px-4 py-3 text-left font-semibold" scope="row">{MONTH_NAMES[month - 1]}</th>
                          <td className="px-4 py-3">
                            {threads.length === 0 && !manual_thread_url && <span className="text-muted-foreground">No discovered threads</span>}
                            <ul className="flex flex-col gap-1.5">
                              {manual_thread_url && <li>
                                <a className="inline-flex items-start gap-1.5 font-medium underline-offset-4 hover:underline" href={manual_thread_url} rel="noreferrer" target="_blank">
                                  <Link2 aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
                                  <span>Manual thread URL</span>
                                </a>
                              </li>}
                              {threads.map((thread) => (
                                <li key={thread.id}>
                                  <a className="inline-flex items-start gap-1.5 font-medium underline-offset-4 hover:underline" href={thread.canonical_url} rel="noreferrer" target="_blank">
                                    <Link2 aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
                                    <span>{thread.title}</span>
                                  </a>
                                </li>
                              ))}
                            </ul>
                            {threads.length > 0 && <p className="mt-1 text-xs text-muted-foreground">{threads.length} matching {threads.length === 1 ? "thread" : "threads"}</p>}
                          </td>
                          <td className="px-4 py-3">
                            <Badge variant={source_linked ? "secondary" : "warning"}>
                              {source_linked ? "Linked" : "Not linked"}
                            </Badge>
                          </td>
                          <td className="px-4 py-3">
                            <form className="flex min-w-[260px] items-center gap-2" onSubmit={async (event) => {
                              event.preventDefault()
                              const url = (manualUrlDrafts[month] ?? manual_thread_url ?? "").trim()
                              try {
                                await api.setManualThreadUrl(results.search.id, month, url)
                                toast.success("Manual thread URL saved")
                                setRefreshToken((token) => token + 1)
                              } catch (error) { toast.error(messageFrom(error, "Could not save manual thread URL.")) }
                            }}>
                              <Input aria-label={`Manual thread URL for ${MONTH_NAMES[month - 1]}`} className="h-8 min-w-0" id={`manual-thread-${month}`} required type="url" placeholder="https://…" value={manualUrlDrafts[month] ?? manual_thread_url ?? ""} onChange={(event) => setManualUrlDrafts((drafts) => ({ ...drafts, [month]: event.target.value }))} />
                              <Button aria-label={`${manual_thread_url ? "Update" : "Save"} ${MONTH_NAMES[month - 1]} URL`} size="sm" type="submit" variant="outline">{manual_thread_url ? "Update" : "Save"}</Button>
                              {manual_thread_url && <Button aria-label={`Remove ${MONTH_NAMES[month - 1]} URL`} className="px-2" size="sm" type="button" variant="ghost" onClick={async () => {
                                try { await api.removeManualThreadUrl(results.search.id, month); toast.success("Manual thread URL removed"); setRefreshToken((token) => token + 1) }
                                catch (error) { toast.error(messageFrom(error, "Could not remove manual thread URL.")) }
                              }}>Remove</Button>}
                            </form>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </section>
        </div>
      )}

      <AlertDialog open={pendingDelete !== null} onOpenChange={(open) => { if (!open) setPendingDelete(null) }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Remove this search?</AlertDialogTitle>
            <AlertDialogDescription>
              The saved term, year, and discovered thread links will be removed. The feed, its years, and its cloud-folder sources stay unchanged.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction onClick={() => void removeSearch()}>Remove search</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
