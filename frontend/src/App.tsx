import { useState } from 'react'
import { Link, NavLink, Route, Routes } from 'react-router'
import { devLogIn, logOut } from './api'
import { Initials, LogInLink } from './components'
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
      <footer>
        Deadlock Coffee Break · Free fan-made fantasy league · Not affiliated with Valve · <Link to="/rules">Rules</Link>{' '}
        · <a href="https://github.com/ArjavTripathi/DeadlockCoffeeBreak">GitHub</a>
      </footer>
    </>
  )
}

function Header() {
  const [open, setOpen] = useState(false)
  return (
    <header data-menu={open ? 'open' : 'closed'}>
      <Link className="brand" to="/">
        <span className="logo" aria-hidden>
          DCB
        </span>
        Deadlock Coffee Break
      </Link>
      <button
        className="button secondary menu-button"
        aria-label="Menu"
        aria-expanded={open}
        aria-controls="menu"
        onClick={() => setOpen(!open)}
      >
        ≡
      </button>
      <div id="menu" className="menu">
        <nav onClick={() => setOpen(false)}>
          {links.map(([to, label]) => (
            <NavLink key={to} to={to}>
              {label}
            </NavLink>
          ))}
        </nav>
        <Account />
      </div>
    </header>
  )
}

function Account() {
  const session = useSession()
  if (session.data) {
    return (
      <details className="account">
        <summary>
          <Initials name={session.data.username} />
          {session.data.username} <small aria-hidden>▾</small>
        </summary>
        <button className="button secondary" onClick={() => logOut().finally(() => window.location.assign('/'))}>
          Log out
        </button>
      </details>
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
