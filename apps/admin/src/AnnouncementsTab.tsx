import { useState, type FormEvent } from 'react';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Field, Notice, PageHead, Panel, Spinner, formatTime, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

// Messages to every team. They appear at the top of the portal at once.
export function AnnouncementsTab()
{
  const list = useLoad(() => unwrap(api.client.GET('/admin/announcements')), []);
  const [body, setBody] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);

  const send = async (event: FormEvent) =>
  {
    event.preventDefault();
    // It goes to every team at once and cannot be unsent, so show what is about to go out.
    if (!window.confirm(`Send this to every team now?\n\n${body.trim()}`))
    {
      return;
    }
    setBusy(true);
    setProblem('');

    try
    {
      await unwrap(api.client.POST('/admin/announcements', { body: { body } }));
      setBody('');
      list.reload();
    }
    catch (error)
    {
      setProblem(error instanceof ApiError ? (Object.values(error.fields)[0] ?? error.message) : 'That did not work.');
    }
    finally
    {
      setBusy(false);
    }
  };

  return (
    <>
      <PageHead title="Announcements" lead="Write a message for every team. Once sent, it cannot be taken back." />
      <Panel title="New message">
        <form onSubmit={(event) => void send(event)}>
          {problem ? <Notice kind="error">{problem}</Notice> : null}
          <Field label="Message" htmlFor="announcement-body" hint="Up to 1000 characters.">
            <textarea id="announcement-body" className="ak-input admin-textarea" value={body} onChange={(event) => setBody(event.target.value)} maxLength={1000} rows={3} />
          </Field>
          <AppButton type="submit" busy={busy} disabled={body.trim() === ''}>
            Send to every team
          </AppButton>
        </form>
      </Panel>

      {list.loading && !list.data ? <Spinner /> : null}
      {list.data && list.data.length > 0 ? (
        <Panel title="Sent so far">
          <ul className="admin-history">
            {list.data.map((item) => (
              <li key={item.id}>
                {item.body}
                <div className="admin-muted">{formatTime(item.createdAt)}</div>
              </li>
            ))}
          </ul>
        </Panel>
      ) : null}
    </>
  );
}
