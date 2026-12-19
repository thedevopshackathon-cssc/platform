import { useEffect, useState } from 'react';
import type { Schemas } from '@hackathon/api-client';
import theme from 'virtual:app-theme';
import { Badge, Notice, PageHead, Shell, Spinner, formatTime, openEventStream } from '@hackathon/app-kit';

type Board = Schemas['Leaderboard'];

// The public standings. They update by themselves the moment anyone scores. Add ?tv=1 for bigger type on a projector.
export function App()
{
  const [board, setBoard] = useState<Board | null>(null);
  const [connected, setConnected] = useState(false);
  const projector = new URLSearchParams(window.location.search).has('tv');

  useEffect(() => openEventStream(
    '/api/v1/leaderboard/stream',
    { leaderboard: (data) => setBoard(data as Board) },
    setConnected,
  ), []);

  return (
    <Shell
      app="Leaderboard"
      wide
      nav={(
        <>
          <a href={theme.urls.portal}>Portal</a>
          <a href={theme.urls.site}>Website</a>
        </>
      )}
      actions={(
        <>
          {board?.frozen ? <Badge tone="warning">Frozen</Badge> : null}
          <span className={`lb-live${connected ? ' lb-live--on' : ''}`} role="status">
            {connected ? 'Live' : 'Reconnecting'}
          </span>
        </>
      )}
    >
      <div className={projector ? 'lb lb--tv' : 'lb'}>
        <PageHead title="Leaderboard" lead={board?.frozen ? 'The board is frozen. It shows the standings from when it froze, and the final results come at the end.' : 'Ranked by points. Ties go to the team that reached the score first.'} />
        {!board ? <Spinner /> : null}
        {board && board.rows.length === 0 ? <Notice>No points scored yet. The first team to solve a step will appear here.</Notice> : null}
        {board && board.rows.length > 0 ? (
          <p className="lb-summary">
            {board.rows.length} {board.rows.length === 1 ? 'team' : 'teams'}. {board.rows[0]?.teamName} leads with {board.rows[0]?.points ?? 0} points.
          </p>
        ) : null}
        {board && board.rows.length > 0 ? (
          <table className="ak-table lb-table">
            <caption className="ak-visually-hidden">Team standings</caption>
            <thead>
              <tr>
                <th scope="col">Rank</th>
                <th scope="col">Team</th>
                <th scope="col" className="lb-number">
                  Solved
                </th>
                <th scope="col" className="lb-number">
                  Points
                </th>
                <th scope="col" className="lb-number">
                  Reached at
                </th>
              </tr>
            </thead>
            <tbody>
              {board.rows.map((row) => (
                <tr key={row.teamName} className={row.rank <= 3 ? `lb-row lb-row--${row.rank}` : 'lb-row'}>
                  <td className="lb-rank">{row.rank}</td>
                  <td className="lb-team">{row.teamName}</td>
                  <td className="lb-number">{row.solved ?? 0}</td>
                  <td className="lb-number lb-points">{row.points}</td>
                  <td className="lb-number lb-time">{formatTime(row.reachedAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : null}
      </div>
    </Shell>
  );
}
