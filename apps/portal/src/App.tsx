import { Link, NavLink, Navigate, Route, Routes } from 'react-router-dom';
import theme from 'virtual:app-theme';
import { AppButton, Shell, Spinner } from '@hackathon/app-kit';
import { ChallengePage } from './pages/ChallengePage.tsx';
import { Challenges } from './pages/Challenges.tsx';
import { Login } from './pages/Login.tsx';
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

  return (
    <Shell
      app="Portal"
      wide
      nav={authed ? (
        <>
          <NavLink to="/challenges">Challenges</NavLink>
          <a href={theme.urls.leaderboard} target="_blank" rel="noreferrer">
            Leaderboard
          </a>
        </>
      ) : null}
      actions={authed ? (
        <>
          <span className="portal-team">{me.team.name}</span>
          <span className="portal-chip">
            <strong>{me.totalPoints}</strong> pts{me.rank ? <span className="portal-chip__rank">#{me.rank}</span> : null}
          </span>
          <AppButton variant="ghost" className="ak-btn--small" onClick={() => void logOut()}>
            Log out
          </AppButton>
        </>
      ) : (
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
        <Route path="/login" element={authed ? <Navigate to="/challenges" replace /> : <Login />} />
        <Route path="/register" element={authed ? <Navigate to="/challenges" replace /> : <Register />} />
        <Route path="/challenges" element={authed ? <Challenges /> : <Navigate to="/login" replace />} />
        <Route path="/challenges/:id" element={authed ? <ChallengePage /> : <Navigate to="/login" replace />} />
        <Route path="*" element={<Navigate to={authed ? '/challenges' : '/login'} replace />} />
      </Routes>
    </Shell>
  );
}
