import { unwrap } from '@hackathon/api-client';
import { Notice, PageHead, Panel, Spinner, formatTime, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

// What each recorded action means, in words an organiser would use.
const actionText: Record<string, string> = {
  'announcement.create': 'Sent an announcement',
  'registration.open': 'Opened registration',
  'registration.close': 'Closed registration',
  'release.create': 'Opened challenges for teams',
  'release.take_back': 'Hid challenges from teams',
  'score.correction': 'Changed a team\'s points',
  'team.approve': 'Accepted a team',
  'team.reject': 'Rejected a team',
  'team.disqualify': 'Disqualified a team',
  'team.reinstate': 'Let a team back in',
  'team.edit': 'Edited a team\'s details',
  'team.delete': 'Deleted a team',
  'team.reset-password': 'Reset a team\'s password',
  'team.reset-machines': 'Reset a team\'s servers',
  'round.start': 'Started the round',
  'round.pause': 'Paused the round',
  'round.resume': 'Resumed the round',
  'round.end': 'Ended the round',
  'round.freeze': 'Froze the leaderboard',
  'round.unfreeze': 'Unfroze the leaderboard',
  'round.prepare': 'Hid all challenges (waiting screen)',
  'round.reveal': 'Showed the challenges again',
};

// Everything an organiser did, newest first. Nothing here can be edited or deleted.
export function AuditTab()
{
  const log = useLoad(() => unwrap(api.client.GET('/admin/audit-log', { params: { query: { limit: 200 } } })), []);

  return (
    <>
      <PageHead title="Audit log" lead="Every organiser action, newest first." />
      {log.loading && !log.data ? <Spinner /> : null}
      {log.error ? <Notice kind="error">{log.error.message}</Notice> : null}
      {log.data && log.data.length === 0 ? <Panel>Nothing has happened yet.</Panel> : null}
      {log.data && log.data.length > 0 ? (
        <Panel className="ak-panel--flush">
          <table className="ak-table">
            <thead>
              <tr>
                <th scope="col">When</th>
                <th scope="col">Who</th>
                <th scope="col">Action</th>
                <th scope="col">Details</th>
              </tr>
            </thead>
            <tbody>
              {log.data.map((entry) => (
                <tr key={entry.id}>
                  <td>{formatTime(entry.createdAt)}</td>
                  <td>{entry.adminEmail ?? 'Automatic'}</td>
                  <td>{actionText[entry.action] ?? entry.action}</td>
                  <td className="admin-muted">{entry.detail && Object.keys(entry.detail).length > 0 ? JSON.stringify(entry.detail) : ''}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Panel>
      ) : null}
    </>
  );
}
