import { useEffect, useMemo, useState } from 'react';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Badge, ConfirmDialog, Field, Notice, PageHead, Panel, Spinner, formatTime, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

// Release challenges. Releasing is one way: a released challenge stays open for every team.
export function ChallengesTab()
{
  const challenges = useLoad(() => unwrap(api.client.GET('/admin/challenges', { params: { query: { round: 1 } } })), []);
  const releases = useLoad(() => unwrap(api.client.GET('/admin/releases')), []);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [label, setLabel] = useState('');
  const [confirming, setConfirming] = useState(false);
  const [key, setKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);

  // Live counts of how many teams opened and solved each challenge.
  useEffect(() =>
  {
    const timer = window.setInterval(challenges.reload, 5000);

    return () => window.clearInterval(timer);
  }, [challenges.reload]);

  const list = useMemo(() => challenges.data ?? [], [challenges.data]);
  const chosen = useMemo(() => list.filter((item) => selected.has(item.id)), [list, selected]);

  const toggle = (id: string) => setSelected((current) =>
  {
    const next = new Set(current);

    if (next.has(id))
    {
      next.delete(id);
    }
    else
    {
      next.add(id);
    }

    return next;
  });

  const startRelease = () =>
  {
    // One key per confirmation, so a double click cannot release twice.
    setKey(crypto.randomUUID());
    setConfirming(true);
  };

  const release = async () =>
  {
    setBusy(true);

    try
    {
      const result = await unwrap(api.client.POST('/admin/releases', {
        params: { header: { 'Idempotency-Key': key } },
        body: { round: 1, challengeIds: chosen.map((item) => item.id), label: label || undefined, confirm: true },
      }));

      setMessage({ kind: 'success', text: `Released ${result.challengeIds.length} challenge${result.challengeIds.length === 1 ? '' : 's'}. Every team sees them now.` });
      setSelected(new Set());
      setLabel('');
      challenges.reload();
      releases.reload();
    }
    catch (error)
    {
      setMessage({ kind: 'error', text: error instanceof ApiError ? error.message : 'The release failed.' });
    }
    finally
    {
      setBusy(false);
      setConfirming(false);
    }
  };

  return (
    <>
      <PageHead eyebrow="Organiser" title="Challenges" lead="Pick challenges and release them. Nothing opens by itself, and a released challenge cannot be taken back." />
      {message ? <Notice kind={message.kind}>{message.text}</Notice> : null}
      {challenges.loading && !challenges.data ? <Spinner /> : null}
      {challenges.error ? <Notice kind="error">{challenges.error.message}</Notice> : null}

      <Panel
        className="ak-panel--flush"
        title={`${list.filter((item) => item.released).length} of ${list.length} released`}
        actions={(
          <div className="admin-release-controls">
            <input className="ak-input admin-label" aria-label="Release label" placeholder="Label, for example Wave 2" value={label} onChange={(event) => setLabel(event.target.value)} />
            <AppButton disabled={chosen.length === 0} onClick={startRelease}>
              Release {chosen.length || ''} now
            </AppButton>
          </div>
        )}
      >
        <table className="ak-table">
          <thead>
            <tr>
              <th scope="col">
                <span className="ak-visually-hidden">Select</span>
              </th>
              <th scope="col">Challenge</th>
              <th scope="col">Track</th>
              <th scope="col">Difficulty</th>
              <th scope="col">Points</th>
              <th scope="col">State</th>
              <th scope="col">Opened</th>
              <th scope="col">Solved</th>
            </tr>
          </thead>
          <tbody>
            {list.map((item) => (
              <tr key={item.id}>
                <td>
                  <input type="checkbox" aria-label={`Select ${item.id}`} disabled={item.released} checked={selected.has(item.id)} onChange={() => toggle(item.id)} />
                </td>
                <td>
                  <strong>{item.title}</strong>
                  <div className="admin-muted">{item.id}</div>
                </td>
                <td>{item.track}</td>
                <td>
                  <Badge tone={item.difficulty}>{item.difficulty}</Badge>
                </td>
                <td>{item.points}</td>
                <td>{item.released ? <Badge tone="success">Released {formatTime(item.releasedAt)}</Badge> : <Badge>Locked</Badge>}</td>
                <td>{item.teamsOpened ?? 0}</td>
                <td>{item.teamsSolved ?? 0}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>

      <Panel title="Release history">
        {releases.data && releases.data.length === 0 ? <p className="admin-muted">Nothing released yet.</p> : null}
        <ul className="admin-history">
          {(releases.data ?? []).map((item) => (
            <li key={item.id}>
              <strong>{item.label ?? 'Release'}</strong> at {formatTime(item.releasedAt)} by {item.releasedBy}: {item.challengeIds.join(', ')}
            </li>
          ))}
        </ul>
      </Panel>

      <ConfirmDialog open={confirming} title={`Release ${chosen.length} challenge${chosen.length === 1 ? '' : 's'} to every team?`} confirmLabel="Release now" busy={busy} onConfirm={() => void release()} onCancel={() => setConfirming(false)}>
        <p>This opens them for all teams at once and cannot be undone.</p>
        <ul>
          {chosen.map((item) => (
            <li key={item.id}>{item.title}</li>
          ))}
        </ul>
        <Field label="Label" htmlFor="release-label-confirm">
          <input id="release-label-confirm" className="ak-input" value={label} onChange={(event) => setLabel(event.target.value)} placeholder="optional" />
        </Field>
      </ConfirmDialog>
    </>
  );
}
