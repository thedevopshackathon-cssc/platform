import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Notice } from '@hackathon/app-kit';
import { api } from '../api.ts';
import { PasswordInput } from '../PasswordInput.tsx';
import { useSession } from '../session.tsx';

// Its own page, so changing a password is one clear task.
export function ChangePassword()
{
  const { me, refresh } = useSession();
  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [problem, setProblem] = useState('');
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  const forced = Boolean(me?.mustChangePassword);

  const submit = async (event: FormEvent) =>
  {
    event.preventDefault();
    setProblem('');
    setDone(false);
    setBusy(true);

    try
    {
      await unwrap(api.client.POST('/auth/change-password', { body: { currentPassword: oldPassword, newPassword } }));
      setOldPassword('');
      setNewPassword('');
      setDone(true);
      await refresh();
    }
    catch (error)
    {
      if (error instanceof ApiError)
      {
        setProblem(Object.values(error.fields)[0] ?? error.message);
      }
      else
      {
        setProblem('Could not reach the server. Check your connection.');
      }
    }
    finally
    {
      setBusy(false);
    }
  };

  return (
    <div className="portal-login">
      <h1 className="portal-login__title">Change password</h1>
      <p className="portal-login__lead">
        {forced ? 'An organiser reset your password. Choose a new one to carry on.' : 'Enter your current password and choose a new one. The old one will stop working.'}
      </p>

      <form className="portal-login__form" onSubmit={(event) => void submit(event)} noValidate>
        {done ? <Notice kind="success">Your password is changed.</Notice> : null}
        {problem ? <Notice kind="error">{problem}</Notice> : null}
        <PasswordInput id="old-password" placeholder="Current password" autoComplete="current-password" value={oldPassword} onChange={setOldPassword} />
        <PasswordInput id="new-password" placeholder="New password" autoComplete="new-password" value={newPassword} onChange={setNewPassword} />
        <p className="portal-hint portal-login__help">Use at least 10 characters.</p>
        <AppButton type="submit" busy={busy} className="portal-login__button">
          Change password
        </AppButton>
      </form>

      {forced && !done ? null : (
        <p className="portal-login__foot">
          Fine with your old password? <Link to="/profile">Back to profile</Link>
        </p>
      )}
    </div>
  );
}
