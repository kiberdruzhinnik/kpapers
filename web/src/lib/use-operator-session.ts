import { useCallback, useEffect, useState } from "react"
import { ApiError, api, type Feed } from "@/lib/api"
import { toast } from "sonner"

type SessionState = "checking" | "signed-out" | "signed-in"

export function useOperatorSession(onSignedOut: () => void) {
  const [session, setSession] = useState<SessionState>("checking")
  const [authError, setAuthError] = useState<string | null>(null)
  const [loginPending, setLoginPending] = useState(false)
  const [feeds, setFeeds] = useState<Feed[]>([])

  const restoreSession = useCallback(async () => {
    try {
      await api.session()
      const loadedFeeds = await api.feeds()
      setFeeds(loadedFeeds)
      setSession("signed-in")
      setAuthError(null)
      return true
    } catch (error) {
      setFeeds([])
      if (error instanceof ApiError && error.status === 401) {
        setSession("signed-out")
        return false
      }
      setSession("signed-out")
      setAuthError("Kpapers is temporarily unavailable. Please try again.")
      return false
    }
  }, [])

  useEffect(() => {
    let mounted = true
    async function restore() {
      try {
        await api.session()
        const loadedFeeds = await api.feeds()
        if (!mounted) return
        setFeeds(loadedFeeds)
        setSession("signed-in")
      } catch (error) {
        if (!mounted) return
        setFeeds([])
        setSession("signed-out")
        if (!(error instanceof ApiError && error.status === 401)) {
          setAuthError("Kpapers is temporarily unavailable. Please try again.")
        }
      }
    }
    void restore()
    return () => { mounted = false }
  }, [])

  async function signIn(username: string, password: string) {
    setLoginPending(true)
    setAuthError(null)
    try {
      await api.login(username, password)
      if (!await restoreSession()) throw new Error("Kpapers could not restore your session. Please try again.")
      setSession("signed-in")
      toast.success("Signed in", { description: "Your publishing workspace is ready." })
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) setAuthError("The username or password is incorrect.")
      else setAuthError(error instanceof Error ? error.message : "Sign in failed. Please try again.")
    } finally {
      setLoginPending(false)
    }
  }

  async function signOut() {
    try {
      await api.logout()
      setFeeds([])
      setSession("signed-out")
      onSignedOut()
      toast.success("Signed out")
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not sign out. Please try again.")
    }
  }

  return { session, authError, loginPending, feeds, setFeeds, signIn, signOut }
}
