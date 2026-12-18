import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, AuthLayout, Field, Notice, Panel } from '@hackathon/app-kit';
import { api } from '../api.ts';

type MemberForm = {
  name: string;
  email: string;
  university: string;
  year: string;
  phone: string;
};

const emptyMember = (): MemberForm => ({ name: '', email: '', university: '', year: '1', phone: '' });
const maxMembers = 4;

export function Register()
{
  const [teamName, setTeamName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [members, setMembers] = useState<MemberForm[]>([emptyMember()]);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState('');
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);

  const changeMember = (
    index: number,
    key: keyof MemberForm,
    value: string,
  ) => setMembers((current) => current.map((
    member,
    position,
  ) => (position === index ? { ...member, [key]: value } : member)));

  const submit = async (event: FormEvent) =>
  {
    event.preventDefault();
    setBusy(true);
    setFields({});
    setFailure('');

    try
    {
      await unwrap(api.client.POST('/auth/register', {
        body: {
          teamName,
          email,
          password,
          members: members.map((member) => ({ name: member.name, email: member.email, university: member.university, year: Number(member.year), phone: member.phone || undefined })),
        },
      }));
      setDone(true);
    }
    catch (error)
    {
      if (error instanceof ApiError)
      {
        setFields(error.fields);
        setFailure(Object.keys(error.fields).length > 0 ? 'Some fields need fixing.' : error.message);
      }
      else
      {
        setFailure('Could not reach the server. Check your connection.');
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
      <AuthLayout
        eyebrow="Team registration"
        title="Team registered"
        steps={['Your registration is saved.', 'The organisers approve your team.', 'Then log in and wait for the round to start.']}
      >
        <Notice kind="success">
          <strong>{teamName}</strong> is registered. The organisers will approve it. Once approved, log in with {email}.
        </Notice>
        <Link className="portal-link" to="/login">
          Go to log in
        </Link>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      tall
      eyebrow="Team registration"
      title="Register your team"
      steps={['The team leader fills this in once.', 'The organisers approve your team.', 'On the day, log in and start fixing servers.']}
    >
      <p className="ak-lead portal-register-lead">The team leader fills this in once. Up to {maxMembers} people. The leader is the first person listed.</p>
      <form onSubmit={(event) => void submit(event)} noValidate>
        {failure ? <Notice kind="error">{failure}</Notice> : null}
        <Panel title="Team and login">
          <Field label="Team name" htmlFor="team-name" error={fields.teamName}>
            <input id="team-name" className="ak-input" value={teamName} onChange={(event) => setTeamName(event.target.value)} required />
          </Field>
          <div className="ak-grid-2">
            <Field label="Leader email (your login)" htmlFor="team-email" error={fields.email}>
              <input id="team-email" className="ak-input" type="email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />
            </Field>
            <Field label="Password" htmlFor="team-password" error={fields.password} hint="At least 10 characters.">
              <input id="team-password" className="ak-input" type="password" autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
            </Field>
          </div>
        </Panel>

        {members.map((
          member,
          index,
        ) => (
          <Panel
            key={index}
            title={index === 0 ? 'Team leader' : `Member ${index + 1}`}
            actions={index > 0 ? (
              <AppButton type="button" variant="ghost" className="ak-btn--small" onClick={() => setMembers((current) => current.filter((
                _member,
                position,
              ) => position !== index))}>
                Remove
              </AppButton>
            ) : null}
          >
            <div className="ak-grid-2">
              <Field label="Full name" htmlFor={`member-${index}-name`} error={fields[`members.${index}.name`]}>
                <input id={`member-${index}-name`} className="ak-input" value={member.name} onChange={(event) => changeMember(index, 'name', event.target.value)} />
              </Field>
              <Field label="Email" htmlFor={`member-${index}-email`} error={fields[`members.${index}.email`]}>
                <input id={`member-${index}-email`} className="ak-input" type="email" value={member.email} onChange={(event) => changeMember(index, 'email', event.target.value)} />
              </Field>
              <Field label="University" htmlFor={`member-${index}-university`} error={fields[`members.${index}.university`]}>
                <input id={`member-${index}-university`} className="ak-input" value={member.university} onChange={(event) => changeMember(index, 'university', event.target.value)} />
              </Field>
              <Field label="Year of study" htmlFor={`member-${index}-year`} error={fields[`members.${index}.year`]}>
                <select id={`member-${index}-year`} className="ak-select" value={member.year} onChange={(event) => changeMember(index, 'year', event.target.value)}>
                  {[1, 2, 3, 4, 5, 6].map((year) => (
                    <option key={year} value={year}>
                      Year {year}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Phone (optional)" htmlFor={`member-${index}-phone`}>
                <input id={`member-${index}-phone`} className="ak-input" type="tel" value={member.phone} onChange={(event) => changeMember(index, 'phone', event.target.value)} />
              </Field>
            </div>
          </Panel>
        ))}
        {fields.members ? <Notice kind="error">{fields.members}</Notice> : null}

        <div className="portal-actions">
          {members.length < maxMembers ? (
            <AppButton type="button" variant="ghost" onClick={() => setMembers((current) => [...current, emptyMember()])}>
              Add a member
            </AppButton>
          ) : null}
          <AppButton type="submit" busy={busy}>
            Register team
          </AppButton>
        </div>
      </form>
      <p className="portal-aside">
        Already registered? <Link to="/login">Log in</Link>
      </p>
    </AuthLayout>
  );
}
