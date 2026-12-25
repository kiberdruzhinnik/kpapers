import { useEffect, useState } from "react"
import { api, type OverviewSummary } from "@/lib/api"

export function useOverviewSummary(enabled: boolean) {
  const [summary, setSummary] = useState<OverviewSummary | null>(null)
  const [summaryLoading, setSummaryLoading] = useState(true)
  const [summaryError, setSummaryError] = useState<string | null>(null)

  useEffect(() => {
    if (!enabled) return
    let mounted = true
    setSummaryLoading(true)
    setSummaryError(null)
    api.overview().then((result) => {
      if (mounted) setSummary(result)
    }).catch(() => {
      if (mounted) setSummaryError("Overview counts could not be loaded.")
    }).finally(() => {
      if (mounted) setSummaryLoading(false)
    })
    return () => { mounted = false }
  }, [enabled])

  return { summary, summaryLoading, summaryError }
}
