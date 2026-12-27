import { useCallback, useEffect, useState } from 'react'
import { ApiError, get } from './api'

export interface Load<T> {
  data: T | null
  error: ApiError | null
  reload: () => void
}

interface Result<T> {
  path: string
  data: T | null
  error: ApiError | null
}

/**
 * Loads JSON from the backend. A null path means "not yet", for a request that
 * needs the answer to an earlier one. With refreshMs it keeps reloading.
 */
export function useLoad<T>(path: string | null, refreshMs?: number): Load<T> {
  const [result, setResult] = useState<Result<T> | null>(null)
  const [version, setVersion] = useState(0)
  const reload = useCallback(() => setVersion((v) => v + 1), [])

  useEffect(() => {
    if (path === null) return
    const controller = new AbortController()
    get<T>(path, controller.signal).then(
      (data) => !controller.signal.aborted && setResult({ path, data, error: null }),
      (error: ApiError) => {
        if (controller.signal.aborted) return
        // A failed refresh keeps showing the data that is already there.
        setResult((old) => (old?.path === path && old.data ? old : { path, data: null, error }))
      },
    )
    return () => controller.abort()
  }, [path, version])

  useEffect(() => {
    if (!refreshMs) return
    const timer = setInterval(reload, refreshMs)
    return () => clearInterval(timer)
  }, [refreshMs, reload])

  // Ignore a result that belongs to the previous path.
  const current = result?.path === path ? result : null
  return { data: current?.data ?? null, error: current?.error ?? null, reload }
}
