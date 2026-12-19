import { useState, type FormEvent } from 'react';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Field, Notice, Panel } from '@hackathon/app-kit';
import { api } from '../api.ts';
import { useSession } from '../session.tsx';

// Who the team is, how it logs in, and a way to choose a new password.
export function Profile()
{
  const { me, refresh } = useSession();
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [again, setAgain] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [done, setDone] = useState(false);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  if (!me)
  {
    return null;
  }

  const leader = me.members.find((member) => member.isLeader);
  const others = me.members.filter((member) => !member.isLeader);

  const submit = async (event: FormEvent) =>
  {
    event.preventDefault();
    setDone(false);
    setProblem('');
    setFields({});

    if (next !== again)
    {
      setFields({ again: 'The two new passwords are different.' });

      return;
    }

    setBusy(true);

    try
    {
      await unwrap(api.client.POST('/auth/change-password', { body: { currentPassword: current, newPassword: next } }));
      setCurrent('');
      setNext('');
      setAgain('');
      setDone(true);
      await refresh();
    }
    catch (error)
    {
      if (error instanceof ApiError && Object.keys(error.fields).length > 0)
      {
        setFields(error.fields);
      }
      else
      {
        setProblem(error instanceof ApiError ? error.message : 'Could not reach the server.');
      }
    }
    finally
    {
      setBusy(false);
    }
  };

  return (
    <div className="portal-profile">
      <h1 className="portal-heading">Profile</h1>

      {me.mustChangePassword ? <Notice kind="info">An organiser reset your password. Choose a new one below to carry on.</Notice> : null}

      <Panel title="Team">
        <dl className="portal-facts">
          <div>
            <dt>Team name</dt>
            <dd>{me.team.name}</dd>
          </div>
          <div>
            <dt>Login email</dt>
            <dd>{me.loginEmail}</dd>
          </div>
          <div>
            <dt>Team leader</dt>
            <dd>{leader ? leader.name : 'Not listed'}</dd>
          </div>
        </dl>
        <p className="portal-hint">Everyone on the team logs in with this email and the team password.</p>
      </Panel>

      <Panel title="Members">
        <ul className="portal-people">
          {[...(leader ? [leader] : []), ...others].map((member) => (
            <li key={member.id}>
              <p className="portal-people__name">
                {member.name}
                {member.isLeader ? <span className="portal-people__tag">Leader</span> : null}
              </p>
              <p className="portal-people__line">{member.email}</p>
              <p className="portal-people__line">
                {member.university}, year {member.year}
                {member.phone ? `, ${member.phone}` : ''}
              </p>
            </li>
          ))}
        </ul>
      </Panel>

      <Panel title="Change password">
        <form onSubmit={(event) => void submit(event)} noValidate>
          {done ? <Notice kind="success">Your password is changed.</Notice> : null}
          {problem ? <Notice kind="error">{problem}</Notice> : null}
          <Field label="Current password" htmlFor="profile-current" error={fields.currentPassword}>
            <input id="profile-current" className="ak-input" type="password" autoComplete="current-password" value={current} onChange={(event) => setCurrent(event.target.value)} required />
          </Field>
          <Field label="New password" htmlFor="profile-new" error={fields.newPassword} hint="At least 10 characters.">
            <input id="profile-new" className="ak-input" type="password" autoComplete="new-password" value={next} onChange={(event) => setNext(event.target.value)} required />
          </Field>
          <Field label="New password again" htmlFor="profile-again" error={fields.again}>
            <input id="profile-again" className="ak-input" type="password" autoComplete="new-password" value={again} onChange={(event) => setAgain(event.target.value)} required />
          </Field>
          <AppButton type="submit" busy={busy}>
            Change password
          </AppButton>
        </form>
      </Panel>
    </div>
  );
}
