import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react"
import { Link2, Pencil, Plus, RefreshCw, Search as SearchIcon, Trash2 } from "lucide-react"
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
      <div>
        <h1>Searches</h1>
        <p className="mt-2 max-w-2xl text-sm text-muted-foreground">
          Track forum threads with one saved term per feed and year. Discovered links stay separate from cloud-folder sources.
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{editing ? "Edit search" : "Create a search"}</CardTitle>
          <CardDescription>
            Each feed can have one search per year with a required term.
            {editing && " Changing the term, year, or feed clears prior matches for this search."}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={submit}>
            <FieldGroup>
              <div className="grid gap-4 sm:max-w-xl">
                <Field data-invalid={Boolean(formError) && !feedId}>
                  <FieldLabel htmlFor="search-feed">Feed</FieldLabel>
                  <select
                    aria-label="Feed"
                    className="h-8 w-full rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 dark:bg-input/30"
                    disabled={feedOptions.length === 0}
                    id="search-feed"
                    onChange={(event) => setFeedId(event.target.value)}
                    value={feedId}
                  >
                    <option value="">Choose a feed</option>
                    {feedOptions.map((feed) => (
                      <option key={feed.id} value={feed.id}>
                        {feed.display_name}{feed.active ? "" : " (archived)"}
                      </option>
                    ))}
                  </select>
                  {feedOptions.length === 0 && (
                    <FieldDescription>Every available feed already has a search for this year.</FieldDescription>
                  )}
                </Field>
                <Field>
                  <FieldLabel htmlFor="search-year">Year</FieldLabel>
                  <Input
                    id="search-year"
                    max={9999}
                    min={1}
                    onChange={(event) => setYear(event.target.value)}
                    type="number"
                    value={year}
                  />
                  <FieldDescription>Any valid year is allowed, even if no cloud folders are configured.</FieldDescription>
                </Field>
                <Field data-invalid={Boolean(formError) && !term.trim()}>
                  <FieldLabel htmlFor="search-term">Search term</FieldLabel>
                  <Input
                    id="search-term"
                    onChange={(event) => setTerm(event.target.value)}
                    placeholder="Например, средство немассовой информации"
                    value={term}
                  />
                </Field>
              </div>
              {formError && <FieldError>{formError}</FieldError>}
              <div className="flex flex-wrap gap-2">
                <Button disabled={saving || (feedOptions.length === 0 && !editing)} type="submit">
                  {editing ? <Pencil aria-hidden="true" data-icon="inline-start" /> : <Plus aria-hidden="true" data-icon="inline-start" />}
                  {saving ? "Saving…" : editing ? "Save changes" : "Create search"}
                </Button>
                {editing && <Button onClick={resetForm} type="button" variant="ghost">Cancel edit</Button>}
              </div>
            </FieldGroup>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Discovery schedule</CardTitle>
          <CardDescription>
            All saved searches are checked sequentially on one global interval. The default is 3600 seconds (hourly).
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="flex flex-wrap items-end gap-3" noValidate onSubmit={saveInterval}>
            <Field className="max-w-48">
              <FieldLabel htmlFor="discovery-interval">Interval (seconds)</FieldLabel>
              <Input
                id="discovery-interval"
                max={MAX_INTERVAL_SECONDS}
                min={MIN_INTERVAL_SECONDS}
                onChange={(event) => setIntervalSeconds(event.target.value)}
                type="number"
                value={intervalSeconds}
              />
            </Field>
            <Button disabled={intervalSaving} type="submit" variant="outline">
              {intervalSaving ? "Saving…" : "Save schedule"}
            </Button>
            {intervalError && <FieldError className="basis-full">{intervalError}</FieldError>}
          </form>
        </CardContent>
      </Card>

      {loadError && <p role="alert" className="rounded-lg border border-destructive/20 bg-destructive/5 px-3 py-2.5 text-sm text-destructive">{loadError}</p>}
      {loading && <p role="status" className="text-sm text-muted-foreground">Loading searches…</p>}

      {!loading && searches.length === 0 && (
        <Card className="border-dashed">
          <CardHeader>
            <CardTitle>No searches yet</CardTitle>
            <CardDescription>Create a search above to start tracking matching forum threads.</CardDescription>
          </CardHeader>
        </Card>
      )}

      {searches.length > 0 && (
        <div className="grid gap-4 lg:grid-cols-[300px_minmax(0,1fr)]">
          <div className="flex flex-col gap-2">
            <h2 className="text-sm font-medium text-muted-foreground">Tracked searches</h2>
            {[...searches].sort((a, b) => a.feed_name.localeCompare(b.feed_name) || a.year - b.year).map((search) => (
              <Card
                className={search.id === selectedId ? "border-primary/50 bg-accent/40" : "cursor-pointer hover:bg-muted/40"}
                key={search.id}
                onClick={() => setSelectedId(search.id)}
              >
                <CardHeader className="gap-1">
                  <CardTitle className="flex items-center justify-between gap-2 text-sm">
                    <span className="truncate">{search.feed_name}</span>
                    <Badge variant={search.last_result === "failure" ? "destructive" : "secondary"}>
                      {search.last_result === "success" ? "OK" : search.last_result === "failure" ? "Failed" : "New"}
                    </Badge>
                  </CardTitle>
                  <CardDescription className="truncate">{search.term} · {search.year}</CardDescription>
                </CardHeader>
                <CardContent className="flex flex-wrap gap-2">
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
          </div>

          <div className="flex flex-col gap-4">
            {selectedSearch && (
              <Card>
                <CardHeader>
                  <CardTitle className="flex items-center gap-2"><SearchIcon aria-hidden="true" className="size-4" />{selectedSearch.feed_name} · {selectedSearch.year}</CardTitle>
                  <CardDescription>
                    Term “{selectedSearch.term}” · year {selectedSearch.year} · {statusLabel(selectedSearch)}
                  </CardDescription>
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
              <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
                {results.months.map(({ month, threads, source_linked, manual_thread_url }) => (
                  <Card className={threads.length === 0 ? "border-dashed" : undefined} key={month}>
                    <CardHeader className="gap-1">
                      <CardTitle className="flex items-center justify-between gap-2 text-base">
                        {MONTH_NAMES[month - 1]}
                        <Badge
                          aria-label={`${source_linked ? "Cloud folder linked" : "No cloud folder linked"} for ${results.search.feed_name}, ${results.search.year}`}
                          className={source_linked ? undefined : "border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-300"}
                          variant={source_linked ? "secondary" : "outline"}
                        >
                          {source_linked ? "Cloud folder linked" : "No cloud folder linked"}
                        </Badge>
                      </CardTitle>
                      <CardDescription>
                        {threads.length === 0
                          ? "No matching threads"
                          : `${threads.length} matching ${threads.length === 1 ? "thread" : "threads"}`}
                      </CardDescription>
                    </CardHeader>
                    <CardContent>
                      {threads.length === 0 && <p className="text-sm text-muted-foreground">No discovered thread for this month.</p>}
                      {(threads.length > 0 || manual_thread_url) && <ul className="flex flex-col gap-2">
                          {manual_thread_url && <li>
                            <a className="flex items-start gap-2 text-sm font-medium underline-offset-4 hover:underline" href={manual_thread_url} rel="noreferrer" target="_blank">
                              <Link2 aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
                              <span>Manual thread URL</span>
                            </a>
                          </li>}
                          {threads.map((thread) => (
                            <li key={thread.id}>
                              <a
                                className="flex items-start gap-2 text-sm font-medium underline-offset-4 hover:underline"
                                href={thread.canonical_url}
                                rel="noreferrer"
                                target="_blank"
                              >
                                <Link2 aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
                                <span>{thread.title}</span>
                              </a>
                            </li>
                          ))}
                        </ul>}
                      <form className="mt-4 flex flex-col gap-2" onSubmit={async (event) => {
                        event.preventDefault()
                        const url = (manualUrlDrafts[month] ?? manual_thread_url ?? "").trim()
                        try {
                          await api.setManualThreadUrl(results.search.id, month, url)
                          toast.success("Manual thread URL saved")
                          setRefreshToken((token) => token + 1)
                        } catch (error) { toast.error(messageFrom(error, "Could not save manual thread URL.")) }
                      }}>
                        <label className="text-xs font-medium" htmlFor={`manual-thread-${month}`}>Manual thread URL</label>
                        <Input id={`manual-thread-${month}`} required type="url" placeholder="https://hq017.skladchik.org/threads/..." value={manualUrlDrafts[month] ?? manual_thread_url ?? ""} onChange={(event) => setManualUrlDrafts((drafts) => ({ ...drafts, [month]: event.target.value }))} />
                        <div className="flex gap-2">
                          <Button size="sm" type="submit" variant="outline">{manual_thread_url ? "Update URL" : "Set URL"}</Button>
                          {manual_thread_url && <Button size="sm" type="button" variant="ghost" onClick={async () => {
                            try { await api.removeManualThreadUrl(results.search.id, month); toast.success("Manual thread URL removed"); setRefreshToken((token) => token + 1) }
                            catch (error) { toast.error(messageFrom(error, "Could not remove manual thread URL.")) }
                          }}>Remove URL</Button>}
                        </div>
                      </form>
                    </CardContent>
                  </Card>
                ))}
              </div>
            )}
          </div>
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
