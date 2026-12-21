import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Notice } from '@hackathon/app-kit';
import { PasswordInput } from '../PasswordInput.tsx';
import { api } from '../api.ts';

// Seconds a person must wait between two "send me a code" clicks. The server enforces the same rule.
const resendWaitSeconds = 60;

// A forgotten password is replaced by proving control of the leader email: ask for a code, then enter it with a new password.
export function ForgotPassword()
{
  const [email, setEmail] = useState('');
  const [codeSent, setCodeSent] = useState(false);
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [problem, setProblem] = useState('');
  const [info, setInfo] = useState('');
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [wait, setWait] = useState(0);

  // Counts the resend wait down to zero.
  useEffect(() =>
  {
    if (wait <= 0)
    {
      return undefined;
    }
    const timer = window.setTimeout(() => setWait((seconds) => seconds - 1), 1000);

    return () => window.clearTimeout(timer);
  }, [wait]);

  const requestCode = async (event?: FormEvent) =>
  {
    event?.preventDefault();
    setBusy(true);
    setProblem('');
    setInfo('');

    try
    {
      await unwrap(api.client.POST('/auth/forgot-password', { body: { email: email.trim() } }));
      setCodeSent(true);
      setWait(resendWaitSeconds);
      setInfo('If that email belongs to a team, a code is on its way. It works for 15 minutes.');
    }
    catch (error)
    {
      setProblem(error instanceof ApiError ? error.message : 'Could not reach the server. Check your connection.');
    }
    finally
    {
      setBusy(false);
    }
  };

  const reset = async (event: FormEvent) =>
  {
    event.preventDefault();
    setBusy(true);
    setProblem('');
    setInfo('');

    try
    {
      await unwrap(api.client.POST('/auth/reset-password', { body: { email: email.trim(), code: code.trim(), newPassword: password } }));
      setDone(true);
    }
    catch (error)
    {
      if (error instanceof ApiError && error.fields.newPassword)
      {
        setProblem(error.fields.newPassword);
      }
      else if (error instanceof ApiError && error.code === 'code_locked')
      {
        setProblem('Too many wrong codes. Ask for a new code.');
      }
      else if (error instanceof ApiError && error.code === 'bad_code')
      {
        setProblem('That code is wrong or has expired. Check the newest email, or ask for a new code.');
      }
      else
      {
        setProblem(error instanceof ApiError ? error.message : 'Could not reach the server. Check your connection.');
      }
    }
    finally
    {
      setBusy(false);
    }
  };

  if (done)
  {
    return (
      <div className="portal-login">
        <h1 className="portal-login__title">Password changed</h1>
        <p className="portal-login__lead">Log in with your new password. Any older login of your team has ended.</p>
        <Link className="ak-btn ak-btn--primary portal-login__button portal-verify__link" to="/login">
          Go to log in
        </Link>
      </div>
    );
  }

  return (
    <div className="portal-login">
      <h1 className="portal-login__title">Reset your password</h1>
      <p className="portal-login__lead">We email a 6 digit code to the team leader&apos;s email.</p>

      <form className="portal-login__form" onSubmit={(event) => void (codeSent ? reset(event) : requestCode(event))} noValidate>
        {problem ? <Notice kind="error">{problem}</Notice> : null}
        {info ? <Notice kind="info">{info}</Notice> : null}

        <label className="ak-visually-hidden" htmlFor="forgot-email">
          Leader email
        </label>
        <input id="forgot-email" className="portal-login__input" type="email" placeholder="Leader email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />

        {codeSent ? (
          <>
            <label className="ak-visually-hidden" htmlFor="forgot-code">
              6 digit code
            </label>
            <input
              id="forgot-code"
              className="portal-login__input portal-verify__code"
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              placeholder="000000"
              value={code}
              onChange={(event) => setCode(event.target.value.replace(/\D/g, ''))}
              required
            />
            <PasswordInput id="forgot-password" placeholder="New password (10 or more characters)" autoComplete="new-password" value={password} onChange={setPassword} />
            <AppButton type="submit" busy={busy} disabled={code.length !== 6 || password.length < 10} className="portal-login__button">
              Set new password
            </AppButton>
            <button type="button" className="portal-login__forgot" disabled={wait > 0 || busy} onClick={() => void requestCode()}>
              {wait > 0 ? `Send a new code in ${wait}s` : 'Send a new code'}
            </button>
          </>
        ) : (
          <AppButton type="submit" busy={busy} disabled={!email.trim()} className="portal-login__button">
            Send me a code
          </AppButton>
        )}
        <p className="portal-login__help">No email? Check your spam folder, or message the organisers on WhatsApp from the phone number you registered.</p>
      </form>

      <p className="portal-login__foot">
        Remembered it? <Link to="/login">Log in</Link>
      </p>
    </div>
  );
}
