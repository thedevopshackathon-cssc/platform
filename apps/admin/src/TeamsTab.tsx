import { useState } from 'react';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { AppButton, Badge, ConfirmDialog, Field, Notice, PageHead, Panel, Spinner, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

type AdminTeam = Schemas['AdminTeam'];
type Action = 'approve' | 'reject' | 'disqualify' | 'reinstate';

const statusTone = { pending: 'warning', approved: 'success', rejected: 'error', disqualified: 'error' } as const;

// A team is "pending" until its leader enters the code from the registration email. Entering the code approves the team by
// itself; "Verify manually" is only for a leader whose email never arrives (organisers check by WhatsApp first).
const statusLabel: Record<string, string> = { pending: 'awaiting email code', approved: 'approved', rejected: 'rejected', disqualified: 'disqualified' };

// Which buttons make sense for each status.
const actionsFor: Record<string, Array<{ action: Action; label: string; variant: 'primary' | 'ghost' | 'danger' }>> = {
  pending: [
    { action: 'approve', label: 'Verify manually', variant: 'ghost' },
    { action: 'reject', label: 'Reject', variant: 'danger' },
  ],
  approved: [{ action: 'disqualify', label: 'Disqualify', variant: 'danger' }],
  rejected: [{ action: 'approve', label: 'Approve', variant: 'primary' }],
  disqualified: [{ action: 'reinstate', label: 'Reinstate', variant: 'ghost' }],
};

export function TeamsTab()
{
  const teams = useLoad(() => unwrap(api.client.GET('/admin/teams')), []);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState('');
  // Resets and point changes that need a second look first.
  const [asking, setAsking] = useState<{ team: AdminTeam; what: 'password' | 'machines' | 'points' } | null>(null);
  const [temporary, setTemporary] = useState<{ team: string; password: string } | null>(null);
  const [points, setPoints] = useState('');
  const [reason, setReason] = useState('');
  const [askProblem, setAskProblem] = useState('');

  const act = async (
    team: AdminTeam,
    action: Action,
  ) =>
  {
    if (action === 'disqualify' && !window.confirm(`Disqualify ${team.name}? They are logged out at once.`))
    {
      return;
    }

    setBusy(`${team.id}:${action}`);
    setMessage('');

    try
    {
      await unwrap(api.client.POST('/admin/teams/{teamId}/{action}', { params: { path: { teamId: team.id, action } }, body: {} }));
      teams.reload();
    }
    catch (error)
    {
      setMessage(error instanceof ApiError ? error.message : 'That did not work.');
    }
    finally
    {
      setBusy('');
    }
  };

  const closeAsking = () =>
  {
    setAsking(null);
    setPoints('');
    setReason('');
    setAskProblem('');
  };

  const confirmAsking = async () =>
  {
    if (!asking)
    {
      return;
    }

    setBusy(`${asking.team.id}:${asking.what}`);
    setAskProblem('');

    try
    {
      if (asking.what === 'password')
      {
        const result = await unwrap(api.client.POST('/admin/teams/{teamId}/{action}', { params: { path: { teamId: asking.team.id, action: 'reset-password' } }, body: {} }));

        setTemporary({ team: asking.team.name, password: result.temporaryPassword ?? '' });
      }
      else if (asking.what === 'machines')
      {
        await unwrap(api.client.POST('/admin/teams/{teamId}/{action}', { params: { path: { teamId: asking.team.id, action: 'reset-progress' } }, body: {} }));
      }
      else
      {
        await unwrap(api.client.POST('/admin/score-corrections', { body: { teamId: asking.team.id, points: Number(points), reason } }));
      }

      closeAsking();
      teams.reload();
    }
    catch (error)
    {
      setAskProblem(error instanceof ApiError ? (Object.values(error.fields)[0] ?? error.message) : 'That did not work.');
    }
    finally
    {
      setBusy('');
    }
  };

  const pending = (teams.data ?? []).filter((team) => team.status === 'pending').length;

  return (
    <>
      <PageHead title="Teams" lead={teams.data ? `${teams.data.length} registered, ${pending} waiting for their email code.` : ''} />
      {message ? <Notice kind="error">{message}</Notice> : null}
      {teams.loading && !teams.data ? <Spinner /> : null}
      {teams.error ? <Notice kind="error">{teams.error.message}</Notice> : null}
      {teams.data && teams.data.length === 0 ? <Panel>No teams have registered yet.</Panel> : null}

      {teams.data && teams.data.length > 0 ? (
        <Panel className="ak-panel--flush">
          <table className="ak-table">
            <thead>
              <tr>
                <th scope="col">Team</th>
                <th scope="col">Status</th>
                <th scope="col">Members</th>
                <th scope="col">Points</th>
                <th scope="col">Actions</th>
              </tr>
            </thead>
            <tbody>
              {teams.data.map((team) => (
                <tr key={team.id}>
                  <td>
                    <strong>{team.name}</strong>
                    <div className="admin-muted">{team.leaderEmail}</div>
                  </td>
                  <td>
                    <Badge tone={statusTone[team.status]}>{statusLabel[team.status] ?? team.status}</Badge>
                  </td>
                  <td>
                    <details>
                      <summary>{team.members.length}</summary>
                      <ul className="admin-members">
                        {team.members.map((member) => (
                          <li key={member.id ?? member.email}>
                            {member.name} · {member.university}, year {member.year}
                            <div className="admin-muted">{member.email}{member.phone ? ` · ${member.phone}` : ''}</div>
                          </li>
                        ))}
                      </ul>
                    </details>
                  </td>
                  <td>{team.totalPoints ?? 0}</td>
                  <td>
                    <div className="admin-actions">
                      {team.status === 'approved' ? (
                        <>
                          <AppButton variant="ghost" className="ak-btn--small" onClick={() => setAsking({ team, what: 'password' })}>
                            Reset password
                          </AppButton>
                          <AppButton variant="ghost" className="ak-btn--small" onClick={() => setAsking({ team, what: 'machines' })}>
                            Reset machines
                          </AppButton>
                          <AppButton variant="ghost" className="ak-btn--small" onClick={() => setAsking({ team, what: 'points' })}>
                            Adjust points
                          </AppButton>
                        </>
                      ) : null}
                      {(actionsFor[team.status] ?? []).map((item) => (
                        <AppButton key={item.action} variant={item.variant} className="ak-btn--small" busy={busy === `${team.id}:${item.action}`} onClick={() => void act(team, item.action)}>
                          {item.label}
                        </AppButton>
                      ))}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Panel>
      ) : null}

      <ConfirmDialog
        open={asking !== null}
        title={asking?.what === 'password' ? `Reset the password for ${asking.team.name}?` : asking?.what === 'machines' ? `Reset every machine for ${asking.team.name}?` : `Adjust points for ${asking?.team.name ?? ''}`}
        confirmLabel={asking?.what === 'password' ? 'Reset password' : asking?.what === 'machines' ? 'Reset machines' : 'Add to the ledger'}
        busy={busy !== ''}
        onConfirm={() => void confirmAsking()}
        onCancel={closeAsking}
      >
        {asking?.what === 'password' ? <p>The team is logged out at once and gets a one-time password to give them. They choose their own at the next login.</p> : null}
        {asking?.what === 'machines' ? <p>Every machine of this team starts again from the beginning. Points and finished questions stay.</p> : null}
        {asking?.what === 'points' ? (
          <>
            <p>This adds a new line to the score history. Nothing already there is changed. Use a negative number to take points off.</p>
            <Field label="Points" htmlFor="adjust-points">
              <input id="adjust-points" className="ak-input" type="number" value={points} onChange={(event) => setPoints(event.target.value)} />
            </Field>
            <Field label="Reason" htmlFor="adjust-reason">
              <input id="adjust-reason" className="ak-input" value={reason} onChange={(event) => setReason(event.target.value)} />
            </Field>
          </>
        ) : null}
        {askProblem ? <Notice kind="error">{askProblem}</Notice> : null}
      </ConfirmDialog>

      <ConfirmDialog open={temporary !== null} title={`New password for ${temporary?.team ?? ''}`} confirmLabel="I have noted it" onConfirm={() => setTemporary(null)} onCancel={() => setTemporary(null)}>
        <p>Give this to the team leader. It is shown only now.</p>
        <p className="admin-secret">{temporary?.password}</p>
      </ConfirmDialog>
    </>
  );
}
