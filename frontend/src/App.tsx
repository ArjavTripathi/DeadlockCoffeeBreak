import { useState } from 'react'
import { NavLink, Route, Routes } from 'react-router'
import { devLogIn, logOut } from './api'
import { LogInLink } from './components'
import { Home } from './pages/Home'
import { LeaderboardPage } from './pages/LeaderboardPage'
import { LineupPage, MyTeam } from './pages/MyTeam'
import { Rules } from './pages/Rules'
import { Schedule } from './pages/Schedule'
import { TeamBuilder } from './pages/TeamBuilder'
import { useSession } from './session'

const links = [
  ['/', 'Home'],
  ['/team', 'Team builder'],
  ['/my-team', 'My team'],
  ['/leaderboard', 'Leaderboard'],
  ['/schedule', 'Schedule'],
  ['/rules', 'Rules'],
] as const

export function App() {
  return (
    <>
      <Header />
      <main>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/team" element={<TeamBuilder />} />
          <Route path="/my-team" element={<MyTeam />} />
          <Route path="/events/:event/lineups/:user" element={<LineupPage />} />
          <Route path="/leaderboard" element={<LeaderboardPage />} />
          <Route path="/schedule" element={<Schedule />} />
          <Route path="/rules" element={<Rules />} />
          <Route path="*" element={<p>Page not found</p>} />
        </Routes>
      </main>
      <footer>Deadlock Coffee Break. A free fan project, not affiliated with Valve.</footer>
    </>
  )
}

function Header() {
  const [open, setOpen] = useState(false)
  return (
    <header data-menu={open ? 'open' : 'closed'}>
      <button className="menu-button" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
        Menu
      </button>
      <nav id="menu" onClick={() => setOpen(false)}>
        <ul>
          {links.map(([to, label]) => (
            <li key={to}>
              <NavLink to={to}>{label}</NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <Account />
    </header>
  )
}

function Account() {
  const session = useSession()
  if (session.data) {
    return (
      <div className="account">
        {session.data.username}{' '}
        <button onClick={() => logOut().finally(() => window.location.assign('/'))}>Log out</button>
      </div>
    )
  }
  if (!session.error) return null
  return (
    <div className="account">
      <LogInLink />
      {import.meta.env.DEV && <DevLogIn onDone={session.reload} />}
    </div>
  )
}

/** Logs in without Discord. It is left out of production builds. */
function DevLogIn({ onDone }: { onDone: () => void }) {
  return (
    <form action={(form: FormData) => devLogIn(String(form.get('username'))).then(onDone)}>
      <input name="username" aria-label="Test username" required />
      <button>Test login</button>
    </form>
  )
}
