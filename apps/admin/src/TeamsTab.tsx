import { useState } from 'react';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { AppButton, Badge, Notice, PageHead, Panel, Spinner, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

type AdminTeam = Schemas['AdminTeam'];
type Action = 'approve' | 'reject' | 'disqualify' | 'reinstate';

const statusTone = { pending: 'warning', approved: 'success', rejected: 'error', disqualified: 'error' } as const;

// Which buttons make sense for each status.
const actionsFor: Record<string, Array<{ action: Action; label: string; variant: 'primary' | 'ghost' | 'danger' }>> = {
  pending: [
    { action: 'approve', label: 'Approve', variant: 'primary' },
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

  const pending = (teams.data ?? []).filter((team) => team.status === 'pending').length;

  return (
    <>
      <PageHead eyebrow="Organiser" title="Teams" lead={teams.data ? `${teams.data.length} registered, ${pending} waiting for approval.` : ''} />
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
                    <Badge tone={statusTone[team.status]}>{team.status}</Badge>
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
    </>
  );
}
