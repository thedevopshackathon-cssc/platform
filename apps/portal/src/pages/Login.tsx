import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ApiError } from '@hackathon/api-client';
import { AppButton, Notice } from '@hackathon/app-kit';
import { useSession } from '../session.tsx';

export function Login()
{
  const { logIn } = useSession();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [problem, setProblem] = useState<ApiError | null>(null);
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [forgot, setForgot] = useState(false);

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
    <div className="portal-login">
      <h1 className="portal-login__title">Welcome back</h1>
      <p className="portal-login__lead">Please enter your details to continue</p>

      <form className="portal-login__form" onSubmit={(event) => void submit(event)} noValidate>
        {problem ? <Notice kind={problem.code === 'team_pending' ? 'info' : 'error'}>{problem.message}</Notice> : null}

        <label className="ak-visually-hidden" htmlFor="login-email">
          Email
        </label>
        <input id="login-email" className="portal-login__input" type="email" placeholder="Email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />

        <label className="ak-visually-hidden" htmlFor="login-password">
          Password
        </label>
        <div className="portal-login__password">
          <input id="login-password" className="portal-login__input" type={showPassword ? 'text' : 'password'} placeholder="Password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
          <button type="button" className="portal-login__eye" aria-label={showPassword ? 'Hide password' : 'Show password'} aria-pressed={showPassword} onClick={() => setShowPassword((value) => !value)}>
            <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z" />
              <circle cx="12" cy="12" r="3" />
              {showPassword ? <path d="M3 3l18 18" /> : null}
            </svg>
          </button>
        </div>

        <button type="button" className="portal-login__forgot" aria-expanded={forgot} onClick={() => setForgot((value) => !value)}>
          Forgot password?
        </button>
        {forgot ? <p className="portal-login__help">Ask the organisers. They can set a new password for your team.</p> : null}

        <AppButton type="submit" busy={busy} className="portal-login__button">
          Log in
        </AppButton>
      </form>

      <p className="portal-login__foot">
        Don&apos;t have a team yet? <Link to="/register">Register your team</Link>
      </p>
    </div>
  );
}
