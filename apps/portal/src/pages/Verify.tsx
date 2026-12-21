import { useEffect, useState, type FormEvent } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Notice } from '@hackathon/app-kit';
import { api } from '../api.ts';

// Seconds a person must wait between two "send me a code" clicks. The server enforces the same rule.
const resendWaitSeconds = 60;

// Where the registration and login pages send people: the leader types the 6 digit code that was emailed to them.
export function Verify()
{
  const location = useLocation();
  const arrived = (location.state ?? {}) as { email?: string; justRegistered?: boolean };
  const [email, setEmail] = useState(arrived.email ?? '');
  const [code, setCode] = useState('');
  const [problem, setProblem] = useState('');
  const [info, setInfo] = useState(arrived.justRegistered ? 'We emailed you a 6-digit code. It works for 15 minutes.' : '');
  const [busy, setBusy] = useState(false);
  const [verified, setVerified] = useState(false);
  const [wait, setWait] = useState(arrived.justRegistered ? resendWaitSeconds : 0);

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

  const submit = async (event: FormEvent) =>
  {
    event.preventDefault();
    setBusy(true);
    setProblem('');
    setInfo('');

    try
    {
      await unwrap(api.client.POST('/auth/verify-email', { body: { email: email.trim(), code: code.trim() } }));
      setVerified(true);
    }
    catch (error)
    {
      if (error instanceof ApiError && error.code === 'code_locked')
      {
        setProblem('Too many wrong codes. Press "Send a new code" and use the newest email.');
      }
      else if (error instanceof ApiError && error.code === 'event_full')
      {
        setProblem('Your email is confirmed, but the event has reached its team limit. Message the organisers on WhatsApp.');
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

  const resend = async () =>
  {
    setProblem('');
    setInfo('');
    if (!email.trim())
    {
      setProblem('Enter your email first.');
      return;
    }

    try
    {
      await unwrap(api.client.POST('/auth/resend-code', { body: { email: email.trim() } }));
      setInfo('If that email is waiting for verification, a new code is on its way. Older codes no longer work.');
      setCode('');
      setWait(resendWaitSeconds);
    }
    catch (error)
    {
      setProblem(error instanceof ApiError ? error.message : 'Could not reach the server. Check your connection.');
    }
  };

  if (verified)
  {
    return (
      <div className="portal-login">
        <h1 className="portal-login__title">Email verified</h1>
        <p className="portal-login__lead">Your team is registered and ready. Log in with your email and password.</p>
        <Link className="ak-btn ak-btn--primary portal-login__button portal-verify__link" to="/login">
          Go to log in
        </Link>
      </div>
    );
  }

  return (
    <div className="portal-login">
      <h1 className="portal-login__title">Verify your email</h1>
      <p className="portal-login__lead">Enter the 6-digit code we emailed you.</p>

      <form className="portal-login__form" onSubmit={(event) => void submit(event)} noValidate>
        {problem ? <Notice kind="error">{problem}</Notice> : null}
        {info ? <Notice kind="info">{info}</Notice> : null}

        <label className="ak-visually-hidden" htmlFor="verify-email">
          Your email
        </label>
        <input id="verify-email" className="portal-login__input" type="email" placeholder="Your email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />

        <label className="ak-visually-hidden" htmlFor="verify-code">
          6 digit code
        </label>
        <input
          id="verify-code"
          className="portal-login__input portal-verify__code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]*"
          maxLength={6}
          placeholder="000000"
          value={code}
          onChange={(event) => setCode(event.target.value.replace(/\D/g, ''))}
          required
        />

        <AppButton type="submit" busy={busy} disabled={code.length !== 6 || !email.trim()} className="portal-login__button">
          Verify
        </AppButton>
        <button type="button" className="portal-login__forgot" disabled={wait > 0} onClick={() => void resend()}>
          {wait > 0 ? `Send a new code in ${wait}s` : 'Send a new code'}
        </button>
        <p className="portal-login__help">No email? Check your spam folder, or message the organisers on WhatsApp.</p>
      </form>

      <p className="portal-login__foot">
        Typed the wrong email? <Link to="/register">Register again</Link>. Your first try is replaced.
      </p>
      <p className="portal-login__foot portal-login__foot--tight">
        Already verified? <Link to="/login">Log in</Link>
      </p>
    </div>
  );
}
