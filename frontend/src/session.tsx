import { createContext, useContext, type ReactNode } from 'react'
import type { User } from './api'
import { useLoad, type Load } from './useLoad'

const Session = createContext<Load<User> | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  return <Session value={useLoad<User>('/api/me')}>{children}</Session>
}

/** The logged-in user. data is null while loading and when logged out. */
export function useSession(): Load<User> {
  const session = useContext(Session)
  if (!session) throw new Error('useSession needs a SessionProvider')
  return session
}
