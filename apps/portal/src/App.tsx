import { User } from '@phosphor-icons/react';
import { Link, NavLink, Navigate, Route, Routes } from 'react-router-dom';
import theme from 'virtual:app-theme';
import { Shell, Spinner } from '@hackathon/app-kit';
import { ChallengePage } from './pages/ChallengePage.tsx';
import { Announcements } from './Announcements.tsx';
import { ChangePassword } from './pages/ChangePassword.tsx';
import { Challenges } from './pages/Challenges.tsx';
import { ForgotPassword } from './pages/ForgotPassword.tsx';
import { Login } from './pages/Login.tsx';
import { Profile } from './pages/Profile.tsx';
import { Register } from './pages/Register.tsx';
import { Verify } from './pages/Verify.tsx';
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
          <a href={theme.urls.site}>Website</a>
          <a href={theme.urls.leaderboard} target="_blank" rel="noreferrer">
            Leaderboard
          </a>
          <button type="button" onClick={() => void logOut()}>
            Log out
          </button>
          <NavLink to="/profile" className="portal-profile-link" aria-label="Profile" title="Profile">
            <User size={22} aria-hidden="true" />
          </NavLink>
        </>
      ) : null}
      actions={authed ? null : (
        <>
          <a className="portal-link" href={theme.urls.site}>
            Website
          </a>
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
        <Route path="/login" element={authed ? <Navigate to={mustChange ? '/profile/password' : '/challenges'} replace /> : <Login />} />
        <Route path="/register" element={authed ? <Navigate to="/challenges" replace /> : <Register />} />
        <Route path="/forgot" element={authed ? <Navigate to="/challenges" replace /> : <ForgotPassword />} />
        <Route path="/verify" element={authed ? <Navigate to="/challenges" replace /> : <Verify />} />
        <Route path="/profile" element={authed ? (mustChange ? <Navigate to="/profile/password" replace /> : <Profile />) : <Navigate to="/login" replace />} />
        <Route path="/profile/password" element={authed ? <ChangePassword /> : <Navigate to="/login" replace />} />
        <Route path="/challenges" element={authed ? (mustChange ? <Navigate to="/profile/password" replace /> : <Challenges />) : <Navigate to="/login" replace />} />
        <Route path="/challenges/:id" element={authed ? (mustChange ? <Navigate to="/profile/password" replace /> : <ChallengePage />) : <Navigate to="/login" replace />} />
        <Route path="*" element={<Navigate to={authed ? (mustChange ? '/profile/password' : '/challenges') : '/login'} replace />} />
      </Routes>
    </Shell>
  );
}
