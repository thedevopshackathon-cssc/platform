import { useEffect, useState, type FormEvent } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Notice } from '@hackathon/app-kit';
import theme from 'virtual:app-theme';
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
  // Said in place of "Didn't get it?" right after a new code was sent.
  const [info, setInfo] = useState('');
  // Coming from registration or login we already know the address, so it is shown, not asked for again.
  const [emailKnown] = useState(Boolean(arrived.email));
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
        setProblem('Too many wrong tries. Send a new code.');
      }
      else if (error instanceof ApiError && error.code === 'event_full')
      {
        setProblem('Your email is confirmed, but the event is full. Message the organisers on WhatsApp.');
      }
      else if (error instanceof ApiError && error.code === 'bad_code')
      {
        setProblem('That code is wrong or expired. Use the newest email.');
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
      setInfo('New code sent. Check your spam folder too.');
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
        <h1 className="portal-login__title">Email confirmed</h1>
        <p className="portal-login__lead">Your team is registered. Log in to get started.</p>
        <Link className="ak-btn ak-btn--primary portal-login__button portal-verify__link" to="/login">
          Go to log in
        </Link>
        {theme.urls.whatsapp ? (
          <a className="ak-btn ak-btn--ghost portal-login__button portal-verify__link portal-verify__whatsapp" href={theme.urls.whatsapp} target="_blank" rel="noreferrer">
            Join the WhatsApp group
          </a>
        ) : null}
      </div>
    );
  }

  return (
    <div className="portal-login">
      <h1 className="portal-login__title">Check your email</h1>
      <p className="portal-login__lead">
        {emailKnown ? <>We sent a 6-digit code to <strong className="portal-verify__address">{email}</strong>. Check your spam folder too.</> : 'Enter your email and the 6-digit code we sent you. Check your spam folder too.'}
      </p>

      <form className="portal-login__form" onSubmit={(event) => void submit(event)} noValidate>
        {problem ? <Notice kind="error">{problem}</Notice> : null}

        {emailKnown ? null : (
          <>
            <label className="ak-visually-hidden" htmlFor="verify-email">
              Your email
            </label>
            <input id="verify-email" className="portal-login__input" type="email" placeholder="Your email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />
          </>
        )}

        <label className="ak-visually-hidden" htmlFor="verify-code">
          6-digit code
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
          Confirm
        </AppButton>
      </form>

      <p className="portal-verify__help">
        {info || 'Didn\'t get it?'}
        <button type="button" className="portal-inline-button" disabled={wait > 0} onClick={() => void resend()}>
          {wait > 0 ? `Send again in ${wait}s` : 'Send a new code'}
        </button>
      </p>
      {emailKnown ? (
        <p className="portal-verify__help portal-verify__help--quiet">
          Wrong email?
          <Link className="portal-inline-button" to="/register">
            Register again
          </Link>
        </p>
      ) : null}
    </div>
  );
}
