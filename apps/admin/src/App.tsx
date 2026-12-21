import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { AppButton, Field, Notice, Panel, Shell, Spinner } from '@hackathon/app-kit';
import { api } from './api.ts';
import { AnnouncementsTab } from './AnnouncementsTab.tsx';
import { AuditTab } from './AuditTab.tsx';
import { ChallengesTab } from './ChallengesTab.tsx';
import { RoundsTab } from './RoundsTab.tsx';
import { TeamsTab } from './TeamsTab.tsx';

type AdminMe = Schemas['AdminMe'];
type Tab = 'teams' | 'challenges' | 'rounds' | 'announcements' | 'audit';

const tabs: Array<{ id: Tab; label: string }> = [
  { id: 'teams', label: 'Teams' },
  { id: 'challenges', label: 'Challenges' },
  { id: 'rounds', label: 'Round 1' },
  { id: 'announcements', label: 'Announcements' },
  { id: 'audit', label: 'Audit log' },
];

function tabFromHash(): Tab
{
  const name = window.location.hash.replace('#/', '');

  return tabs.some((tab) => tab.id === name) ? (name as Tab) : 'teams';
}

export function App()
{
  const [admin, setAdmin] = useState<AdminMe | null>(null);
  const [checking, setChecking] = useState(true);
  const [tab, setTab] = useState<Tab>(tabFromHash);

  useEffect(() =>
  {
    unwrap(api.client.GET('/admin/me'))
      .then((current) =>
      {
        api.setCsrfToken(current.csrfToken);
        setAdmin(current);
      })
      .catch(() => setAdmin(null))
      .finally(() => setChecking(false));
  }, []);

  useEffect(() =>
  {
    const onChange = () => setTab(tabFromHash());

    window.addEventListener('hashchange', onChange);

    return () => window.removeEventListener('hashchange', onChange);
  }, []);

  const logOut = useCallback(async () =>
  {
    await api.client.POST('/auth/logout');
    setAdmin(null);
  }, []);

  if (checking)
  {
    return (
      <div className="ak-center">
        <Spinner />
      </div>
    );
  }

  if (!admin)
  {
    return (
      <Shell app="Admin">
        <AdminLogin
          onLoggedIn={(current) =>
          {
            api.setCsrfToken(current.csrfToken);
            setAdmin(current);
          }}
        />
      </Shell>
    );
  }

  return (
    <Shell
      app="Admin"
      wide
      nav={tabs.map((item) => (
        <a key={item.id} href={`#/${item.id}`} aria-current={tab === item.id ? 'page' : undefined}>
          {item.label}
        </a>
      ))}
      actions={(
        <>
          <span className="admin-who">{admin.email}</span>
          <AppButton variant="ghost" className="ak-btn--small" onClick={() => void logOut()}>
            Log out
          </AppButton>
        </>
      )}
    >
      {tab === 'teams' ? <TeamsTab /> : null}
      {tab === 'challenges' ? <ChallengesTab /> : null}
      {tab === 'rounds' ? <RoundsTab /> : null}
      {tab === 'announcements' ? <AnnouncementsTab /> : null}
      {tab === 'audit' ? <AuditTab /> : null}
    </Shell>
  );
}

function AdminLogin({ onLoggedIn }: { onLoggedIn: (admin: AdminMe) => void })
{
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (event: FormEvent) =>
  {
    event.preventDefault();
    setBusy(true);
    setProblem('');

    try
    {
      onLoggedIn(await unwrap(api.client.POST('/admin/auth/login', { body: { email, password } })));
    }
    catch (error)
    {
      setProblem(error instanceof ApiError ? error.message : 'Could not reach the server.');
    }
    finally
    {
      setBusy(false);
    }
  };

  return (
    <div className="admin-narrow">
      <h1 className="ak-title">Organiser login</h1>
      <Panel>
        <form onSubmit={(event) => void submit(event)}>
          {problem ? <Notice kind="error">{problem}</Notice> : null}
          <Field label="Email" htmlFor="admin-email">
            <input id="admin-email" className="ak-input" type="email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required />
          </Field>
          <Field label="Password" htmlFor="admin-password">
            <input id="admin-password" className="ak-input" type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
          </Field>
          <AppButton type="submit" busy={busy}>
            Log in
          </AppButton>
        </form>
      </Panel>
    </div>
  );
}
