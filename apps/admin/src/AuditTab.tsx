import { unwrap } from '@hackathon/api-client';
import { Notice, PageHead, Panel, Spinner, formatTime, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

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
                  <td>{entry.adminEmail ?? 'system'}</td>
                  <td>{entry.action}</td>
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
