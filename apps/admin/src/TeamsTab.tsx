import { useState } from 'react';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { AppButton, Badge, ConfirmDialog, Field, Notice, PageHead, Panel, Spinner, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

type AdminTeam = Schemas['AdminTeam'];
type Action = 'approve' | 'reject' | 'disqualify' | 'reinstate';
type EditMember = { id: string; name: string; email: string; university: string; year: string; phone: string; isLeader: boolean };

// Spreadsheet programs run a cell that starts with = + - or @ as a formula, so such cells get a leading quote.
const csvCell = (value: string | number | undefined) =>
{
  const text = String(value ?? '');
  const safe = /^[=+\-@\t\r]/.test(text) ? `'${text}` : text;

  return `"${safe.replace(/"/g, '""')}"`;
};

const statusTone = { pending: 'warning', approved: 'success', rejected: 'error', disqualified: 'error' } as const;

// A team is "pending" until its leader enters the code from the registration email. Entering the code approves the team by
// itself; "Verify manually" is only for a leader whose email never arrives (organisers check by WhatsApp first).
const statusLabel: Record<string, string> = { pending: 'email not confirmed', approved: 'approved', rejected: 'rejected', disqualified: 'disqualified' };

// Which buttons make sense for each status.
const actionsFor: Record<string, Array<{ action: Action; label: string; variant: 'primary' | 'ghost' | 'danger' }>> = {
  pending: [
    { action: 'approve', label: 'Confirm email for them', variant: 'ghost' },
    { action: 'reject', label: 'Reject', variant: 'danger' },
  ],
  approved: [{ action: 'disqualify', label: 'Disqualify', variant: 'danger' }],
  rejected: [{ action: 'approve', label: 'Accept', variant: 'primary' }],
  disqualified: [{ action: 'reinstate', label: 'Let back in', variant: 'ghost' }],
};

export function TeamsTab()
{
  const teams = useLoad(() => unwrap(api.client.GET('/admin/teams')), []);
  // Whether teams can register now, read from the public event.
  const event = useLoad(() => unwrap(api.client.GET('/event')), []);
  const registrationOpen = event.data?.registration?.open ?? false;
  // Narrows the table by team name, leader email or any member's name or email.
  const [query, setQuery] = useState('');
  const [copied, setCopied] = useState(false);
  const [editing, setEditing] = useState<{ team: AdminTeam; name: string; email: string; members: EditMember[] } | null>(null);
  const [editProblems, setEditProblems] = useState<Record<string, string>>({});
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

  const setRegistration = async (open: boolean) =>
  {
    setBusy('registration');
    setMessage('');

    try
    {
      await unwrap(api.client.POST('/admin/registration', { body: { open } }));
      event.reload();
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

  // One row per person, so the committee can email or message everyone from a spreadsheet.
  const exportCsv = () =>
  {
    const rows = [['Team', 'Status', 'Role', 'Name', 'Email', 'Phone', 'University', 'Year']];

    for (const team of teams.data ?? [])
    {
      for (const member of team.members)
      {
        rows.push([team.name, team.status, member.isLeader ? 'leader' : 'member', member.name, member.email, member.phone ?? '', member.university, String(member.year)]);
      }
    }
    const blob = new Blob([`\uFEFF${rows.map((row) => row.map(csvCell).join(',')).join('\r\n')}`], { type: 'text/csv;charset=utf-8' });
    const link = document.createElement('a');

    link.href = URL.createObjectURL(blob);
    link.download = 'teams.csv';
    link.click();
    URL.revokeObjectURL(link.href);
  };

  const startEditing = (team: AdminTeam) =>
  {
    setEditProblems({});
    setEditing({
      team,
      name: team.name,
      email: team.leaderEmail,
      members: team.members.map((member) => ({
        id: member.id ?? '', name: member.name, email: member.email, university: member.university, year: String(member.year), phone: member.phone ?? '', isLeader: Boolean(member.isLeader),
      })),
    });
  };

  const saveEditing = async () =>
  {
    if (!editing)
    {
      return;
    }
    setBusy('edit');
    setEditProblems({});

    try
    {
      await unwrap(api.client.PATCH('/admin/teams/{id}', {
        params: { path: { id: editing.team.id } },
        body: {
          teamName: editing.name,
          email: editing.email,
          members: editing.members.map((member) => ({ id: member.id, name: member.name, email: member.email, university: member.university, year: Number(member.year), phone: member.phone })),
        },
      }));
      setEditing(null);
      teams.reload();
    }
    catch (error)
    {
      setEditProblems(error instanceof ApiError && Object.keys(error.fields).length > 0 ? error.fields : { form: error instanceof ApiError ? error.message : 'That did not work.' });
    }
    finally
    {
      setBusy('');
    }
  };

  const deleteTeam = async (team: AdminTeam) =>
  {
    if (!window.confirm(`Delete ${team.name}? This removes the team and its members for good. It only works while the team has no points or progress.`))
    {
      return;
    }
    setBusy(`${team.id}:delete`);
    setMessage('');

    try
    {
      await unwrap(api.client.DELETE('/admin/teams/{id}', { params: { path: { id: team.id } } }));
      teams.reload();
    }
    catch (error)
    {
      setMessage(error instanceof ApiError && error.status === 409 ? 'That team has already played. Disqualify it instead.' : error instanceof ApiError ? error.message : 'That did not work.');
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

  const needle = query.trim().toLowerCase();
  const visibleTeams = (teams.data ?? []).filter((team) => needle === '' || [team.name, team.leaderEmail, ...team.members.flatMap((member) => [member.name, member.email])].some((text) => text.toLowerCase().includes(needle)));
  const pending = (teams.data ?? []).filter((team) => team.status === 'pending').length;

  return (
    <>
      <PageHead title="Teams" lead={teams.data ? `${teams.data.length} registered, ${pending} ${pending === 1 ? 'has' : 'have'} not confirmed ${pending === 1 ? 'its' : 'their'} email.` : ''} />
      <Panel title="Registration">
        <p>
          {registrationOpen ? 'Registration is open. Teams can register now.' : 'Registration is closed. Nobody can register until you open it.'}
        </p>
        <div className="admin-actions">
          <AppButton variant={registrationOpen ? 'danger' : 'primary'} busy={busy === 'registration'} onClick={() => void setRegistration(!registrationOpen)}>
            {registrationOpen ? 'Close registration' : 'Open registration'}
          </AppButton>
          <AppButton variant="ghost" disabled={!teams.data || teams.data.length === 0} onClick={exportCsv}>
            Download everyone as CSV
          </AppButton>
        </div>
      </Panel>
      {message ? <Notice kind="error">{message}</Notice> : null}
      {teams.loading && !teams.data ? <Spinner /> : null}
      {teams.error ? <Notice kind="error">{teams.error.message}</Notice> : null}
      {teams.data && teams.data.length === 0 ? <Panel>No teams have registered yet.</Panel> : null}

      {teams.data && teams.data.length > 0 ? (
        <input className="ak-input admin-search" type="search" aria-label="Search teams" placeholder="Search by team name, name or email" value={query} onChange={(event) => setQuery(event.target.value)} />
      ) : null}
      {teams.data && teams.data.length > 0 && visibleTeams.length === 0 ? <Panel>No team matches &quot;{query.trim()}&quot;.</Panel> : null}

      {teams.data && visibleTeams.length > 0 ? (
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
              {visibleTeams.map((team) => (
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
                            Reset servers
                          </AppButton>
                          <AppButton variant="ghost" className="ak-btn--small" onClick={() => setAsking({ team, what: 'points' })}>
                            Adjust points
                          </AppButton>
                        </>
                      ) : null}
                      <AppButton variant="ghost" className="ak-btn--small" onClick={() => startEditing(team)}>
                        Edit details
                      </AppButton>
                      <AppButton variant="danger" className="ak-btn--small" busy={busy === `${team.id}:delete`} onClick={() => void deleteTeam(team)}>
                        Delete
                      </AppButton>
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
        title={asking?.what === 'password' ? `Reset the password for ${asking.team.name}?` : asking?.what === 'machines' ? `Reset every server for ${asking.team.name}?` : `Adjust points for ${asking?.team.name ?? ''}`}
        confirmLabel={asking?.what === 'password' ? 'Reset password' : asking?.what === 'machines' ? 'Reset servers' : 'Add points'}
        busy={busy !== ''}
        onConfirm={() => void confirmAsking()}
        onCancel={closeAsking}
      >
        {asking?.what === 'password' ? <p>The team is logged out at once and gets a one-time password to give them. They choose their own at the next login.</p> : null}
        {asking?.what === 'machines' ? <p>Every server of this team starts again from the beginning. Points and finished questions stay.</p> : null}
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

      <ConfirmDialog open={editing !== null} title={`Edit ${editing?.team.name ?? ''}`} confirmLabel="Save changes" busy={busy === 'edit'} onConfirm={() => void saveEditing()} onCancel={() => setEditing(null)}>
        {editing ? (
          <>
            {editProblems.form ? <Notice kind="error">{editProblems.form}</Notice> : null}
            <p>If the leader email was a typo, fix it here. A team that has not confirmed its email gets a new code at the corrected address.</p>
            <Field label="Team name" htmlFor="edit-name" error={editProblems.teamName}>
              <input id="edit-name" className="ak-input" value={editing.name} onChange={(event) => setEditing({ ...editing, name: event.target.value })} />
            </Field>
            <Field label="Leader email (the login)" htmlFor="edit-email" error={editProblems.email}>
              <input id="edit-email" className="ak-input" type="email" value={editing.email} onChange={(event) => setEditing({ ...editing, email: event.target.value })} />
            </Field>
            {editing.members.map((
              member,
              index,
            ) => (
              <div key={member.id} className="admin-edit-member">
                <strong>{member.isLeader ? 'Leader' : `Teammate ${index}`}</strong>
                <div className="ak-grid-2">
                  <Field label="Name" htmlFor={`edit-${index}-name`} error={editProblems[`members.${index}.name`]}>
                    <input id={`edit-${index}-name`} className="ak-input" value={member.name} onChange={(event) => setEditing({ ...editing, members: editing.members.map((
                      item,
                      position,
                    ) => (position === index ? { ...item, name: event.target.value } : item)) })} />
                  </Field>
                  {member.isLeader ? null : (
                    <Field label="Email" htmlFor={`edit-${index}-email`} error={editProblems[`members.${index}.email`]}>
                      <input id={`edit-${index}-email`} className="ak-input" type="email" value={member.email} onChange={(event) => setEditing({ ...editing, members: editing.members.map((
                        item,
                        position,
                      ) => (position === index ? { ...item, email: event.target.value } : item)) })} />
                    </Field>
                  )}
                  <Field label="Phone" htmlFor={`edit-${index}-phone`} error={editProblems[`members.${index}.phone`]}>
                    <input id={`edit-${index}-phone`} className="ak-input" value={member.phone} onChange={(event) => setEditing({ ...editing, members: editing.members.map((
                      item,
                      position,
                    ) => (position === index ? { ...item, phone: event.target.value } : item)) })} />
                  </Field>
                  <Field label="University" htmlFor={`edit-${index}-university`} error={editProblems[`members.${index}.university`]}>
                    <input id={`edit-${index}-university`} className="ak-input" value={member.university} onChange={(event) => setEditing({ ...editing, members: editing.members.map((
                      item,
                      position,
                    ) => (position === index ? { ...item, university: event.target.value } : item)) })} />
                  </Field>
                </div>
              </div>
            ))}
          </>
        ) : null}
      </ConfirmDialog>

      <ConfirmDialog open={temporary !== null} title={`New password for ${temporary?.team ?? ''}`} confirmLabel="I have noted it" onConfirm={() => setTemporary(null)} onCancel={() => setTemporary(null)}>
        <p>Give this to the team leader. It is shown only now.</p>
        <p className="admin-secret">{temporary?.password}</p>
        <AppButton
          variant="ghost"
          onClick={() =>
          {
            void navigator.clipboard.writeText(temporary?.password ?? '').then(() => setCopied(true));
          }}
        >
          {copied ? 'Copied' : 'Copy password'}
        </AppButton>
      </ConfirmDialog>
    </>
  );
}
