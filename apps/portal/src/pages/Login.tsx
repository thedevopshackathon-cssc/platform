import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ApiError } from '@hackathon/api-client';
import { AppButton, AuthLayout, Field, Notice } from '@hackathon/app-kit';
import { useSession } from '../session.tsx';

export function Login()
{
  const { logIn } = useSession();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [problem, setProblem] = useState<ApiError | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (event: FormEvent) =>
  {
    event.preventDefault();
    setBusy(true);
    setProblem(null);

    try
    {
      await logIn(email, password);
      navigate('/challenges');
    }
    catch (error)
    {
      setProblem(error instanceof ApiError ? error : new ApiError(0, 'network', 'Could not reach the server. Check your connection.'));
    }
    finally
    {
      setBusy(false);
    }
  };

  return (
    <AuthLayout
      eyebrow="Team login"
      title="Log in"
      steps={['One login for the whole team, set up by the leader.', 'Each challenge gives you a broken server in your browser.', 'Fix it, press Verify, and climb the leaderboard.']}
    >
      <form onSubmit={(event) => void submit(event)} noValidate>
        {problem ? <Notice kind={problem.code === 'team_pending' ? 'info' : 'error'}>{problem.message}</Notice> : null}
        <Field label="Email" htmlFor="login-email">
          <input id="login-email" className="ak-input" type="email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />
        </Field>
        <Field label="Password" htmlFor="login-password">
          <input id="login-password" className="ak-input" type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
        </Field>
        <AppButton type="submit" busy={busy} className="portal-wide-button">
          Log in
        </AppButton>
      </form>
      <p className="portal-aside">
        No team yet? <Link to="/register">Register your team</Link>
      </p>
    </AuthLayout>
  );
}
