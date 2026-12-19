import { Link, NavLink, Navigate, Route, Routes } from 'react-router-dom';
import theme from 'virtual:app-theme';
import { Shell, Spinner } from '@hackathon/app-kit';
import { ChallengePage } from './pages/ChallengePage.tsx';
import { Announcements } from './Announcements.tsx';
import { Challenges } from './pages/Challenges.tsx';
import { Login } from './pages/Login.tsx';
import { Profile } from './pages/Profile.tsx';
import { Register } from './pages/Register.tsx';
import { useSession } from './session.tsx';

export function App()
{
  const { status, me, logOut } = useSession();

  if (status === 'loading')
  {
    return (
      <div className="ak-center">
        <Spinner label="Loading" />
      </div>
    );
  }

  const authed = status === 'authed' && me;
  // After an organiser reset the team has to choose its own password before anything else.
  const mustChange = Boolean(authed && me.mustChangePassword);

  return (
    <Shell
      app="Portal"
      wide
      banner={authed ? <Announcements /> : null}
      nav={authed ? (
        <>
          <NavLink to="/challenges">Challenges</NavLink>
          <a href={theme.urls.leaderboard} target="_blank" rel="noreferrer">
            Leaderboard
          </a>
          <NavLink to="/profile" className="portal-profile-link" aria-label="Profile" title="Profile">
            <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <circle cx="12" cy="8" r="4" />
              <path d="M4 21c0-4.4 3.6-7 8-7s8 2.6 8 7" />
            </svg>
          </NavLink>
          <button type="button" onClick={() => void logOut()}>
            Log out
          </button>
        </>
      ) : null}
      actions={authed ? null : (
        <>
          <Link className="portal-link" to="/login">
            Log in
          </Link>
          <Link className="portal-link" to="/register">
            Register a team
          </Link>
        </>
      )}
    >
      <Routes>
        <Route path="/login" element={authed ? <Navigate to={mustChange ? '/profile' : '/challenges'} replace /> : <Login />} />
        <Route path="/register" element={authed ? <Navigate to="/challenges" replace /> : <Register />} />
        <Route path="/profile" element={authed ? <Profile /> : <Navigate to="/login" replace />} />
        <Route path="/challenges" element={authed ? (mustChange ? <Navigate to="/profile" replace /> : <Challenges />) : <Navigate to="/login" replace />} />
        <Route path="/challenges/:id" element={authed ? (mustChange ? <Navigate to="/profile" replace /> : <ChallengePage />) : <Navigate to="/login" replace />} />
        <Route path="*" element={<Navigate to={authed ? (mustChange ? '/profile' : '/challenges') : '/login'} replace />} />
      </Routes>
    </Shell>
  );
}
