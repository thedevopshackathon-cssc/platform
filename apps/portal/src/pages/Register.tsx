import { useEffect, useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import theme from 'virtual:app-theme';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, AuthLayout, Field, Notice, Panel, Spinner } from '@hackathon/app-kit';
import { api } from '../api.ts';

type MemberForm = {
  name: string;
  email: string;
  university: string;
  year: string;
  phone: string;
};

type Rules = { open: boolean; teamMinSize: number; teamMaxSize: number };

const emptyMember = (): MemberForm => ({ name: '', email: '', university: '', year: '1', phone: '' });

export function Register()
{
  const navigate = useNavigate();
  // What the server allows right now: whether registration is open and how big a team must be (the leader included).
  const [rules, setRules] = useState<Rules | null>(null);
  const [rulesFailed, setRulesFailed] = useState(false);
  const [teamName, setTeamName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [members, setMembers] = useState<MemberForm[]>([emptyMember()]);
  const [consent, setConsent] = useState(false);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState('');
  const [busy, setBusy] = useState(false);

  // Loads the rules, then starts the form with the smallest allowed team so nobody has to press "Add" for the required people.
  useEffect(() =>
  {
    let cancelled = false;

    unwrap(api.client.GET('/event'))
      .then((event) =>
      {
        if (cancelled)
        {
          return;
        }
        const registration = event.registration ?? { open: true, teamMinSize: 1, teamMaxSize: 4 };

        setRules(registration);
        setMembers(Array.from({ length: Math.max(registration.teamMinSize, 1) }, emptyMember));
      })
      .catch(() => setRulesFailed(true));

    return () =>
    {
      cancelled = true;
    };
  }, []);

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
          consent,
          members: members.map((
            member,
            index,
          ) => ({
            name: member.name,
            // The leader logs in with the email above, so it is the leader's email too.
            email: index === 0 ? email : member.email,
            university: member.university,
            year: Number(member.year),
            phone: member.phone,
          })),
        },
      }));
      // The leader now enters the 6 digit code that was emailed to them.
      navigate('/verify', { state: { email: email.trim(), justRegistered: true } });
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

  if (rulesFailed)
  {
    return (
      <AuthLayout title="Register your team" steps={[]}>
        <Notice kind="error">Could not reach the server. Check your connection and reload the page.</Notice>
      </AuthLayout>
    );
  }

  if (!rules)
  {
    return (
      <div className="ak-center">
        <Spinner label="Loading" />
      </div>
    );
  }

  if (!rules.open)
  {
    return (
      <AuthLayout title="Registration hasn&apos;t opened yet" steps={[]}>
        <p className="ak-lead portal-closed__text">We&apos;ll announce the date on our website and in the WhatsApp group. Come back then to sign up your team.</p>
        <a className="ak-btn ak-btn--primary portal-closed__action" href={theme.urls.site}>
          Back to the website
        </a>
      </AuthLayout>
    );
  }

  const minSize = Math.max(rules.teamMinSize, 1);
  const maxSize = Math.max(rules.teamMaxSize, minSize);
  const teammates = `${minSize - 1} to ${maxSize - 1}`;

  return (
    <AuthLayout
      tall
      title="Register your team"
      steps={['The team leader fills this in once.', 'Confirm the leader email with the code we send.', 'On the day, log in and start fixing servers.']}
    >
      <p className="ak-lead portal-register-lead">
        The team leader fills this in once. A team is the leader plus {teammates} teammates, {minSize} to {maxSize} people in all. Every person needs a different email
        and a phone number.
      </p>
      <form onSubmit={(event) => void submit(event)} noValidate>
        {failure ? <Notice kind="error">{failure}</Notice> : null}
        <Panel title="Team and login">
          <Field label="Team name" htmlFor="team-name" error={fields.teamName}>
            <input id="team-name" className="ak-input" value={teamName} onChange={(event) => setTeamName(event.target.value)} required />
          </Field>
          <div className="ak-grid-2">
            <Field label="Leader email (your login, we send a code here)" htmlFor="team-email" error={fields.email}>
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
            title={index === 0 ? 'Team leader (you)' : `Teammate ${index}`}
            actions={index >= minSize ? (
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
              {index === 0 ? null : (
                <Field label="Email" htmlFor={`member-${index}-email`} error={fields[`members.${index}.email`]}>
                  <input id={`member-${index}-email`} className="ak-input" type="email" value={member.email} onChange={(event) => changeMember(index, 'email', event.target.value)} />
                </Field>
              )}
              <Field label="Phone number" htmlFor={`member-${index}-phone`} error={fields[`members.${index}.phone`]}>
                <input id={`member-${index}-phone`} className="ak-input" type="tel" autoComplete="tel" value={member.phone} onChange={(event) => changeMember(index, 'phone', event.target.value)} />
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
            </div>
          </Panel>
        ))}
        {fields.members ? <Notice kind="error">{fields.members}</Notice> : null}

        <label className="portal-consent">
          <input type="checkbox" checked={consent} onChange={(event) => setConsent(event.target.checked)} />
          <span>
            I have shown the <a href={`${theme.urls.site}#privacy`} target="_blank" rel="noreferrer">privacy notice</a> and the <a href={`${theme.urls.site}#rules`} target="_blank" rel="noreferrer">rules</a> to every
            person on my team, and they agree to them.
          </span>
        </label>
        {fields.consent ? <Notice kind="error">{fields.consent}</Notice> : null}

        <div className="portal-actions">
          {members.length < maxSize ? (
            <AppButton type="button" variant="ghost" onClick={() => setMembers((current) => [...current, emptyMember()])}>
              Add a teammate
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
