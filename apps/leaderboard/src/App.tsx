import { useEffect, useMemo, useState } from 'react';
import { ArrowDown, ArrowUp, ArrowsDownUp, Globe, GraduationCap, MagnifyingGlass, SignIn } from '@phosphor-icons/react';
import type { Schemas } from '@hackathon/api-client';
import theme from 'virtual:app-theme';
import { Notice, Pager, Shell, openEventStream } from '@hackathon/app-kit';
import { InvestigationScene } from '@hackathon/ui';

type Board = Schemas['Leaderboard'];
type Row = Board['rows'][number];
type SortKey = 'points' | 'name';

// Teams on each page.
const perPage = 10;

// The public standings. They update by themselves the moment anyone scores. Add ?tv=1 for bigger type on a projector.
export function App()
{
  const [board, setBoard] = useState<Board | null>(null);
  const [connected, setConnected] = useState(false);
  const [search, setSearch] = useState('');
  const [sort, setSort] = useState<{ key: SortKey; descending: boolean }>({ key: 'points', descending: true });
  const [page, setPage] = useState(1);
  const projector = new URLSearchParams(window.location.search).has('tv');

  useEffect(() => openEventStream(
    '/api/v1/leaderboard/stream',
    { leaderboard: (data) => setBoard(data as Board) },
    setConnected,
  ), []);

  // Search, then sort, then cut out the page. The rank on each row never changes, so the top three stay highlighted
  // whatever the order, the search or the page.
  const shown = useMemo(() =>
  {
    const words = search.trim().toLowerCase();
    const matching = (board?.rows ?? []).filter((row) => row.teamName.toLowerCase().includes(words));
    const direction = sort.descending ? -1 : 1;

    return [...matching].sort((
      left,
      right,
    ) => (sort.key === 'name' ? left.teamName.localeCompare(right.teamName) : left.points - right.points || right.rank - left.rank) * direction);
  }, [board, search, sort]);

  const pages = Math.max(1, Math.ceil(shown.length / perPage));
  const current = Math.min(page, pages);
  const visible = shown.slice((current - 1) * perPage, current * perPage);

  const choose = (key: SortKey) =>
  {
    setPage(1);
    setSort((before) => (before.key === key ? { key, descending: !before.descending } : { key, descending: key === 'points' }));
  };

  return (
    <Shell
      app="Leaderboard"
      wide
      actions={(
        <>
          {board?.frozen ? <span className="lb-frozen">Frozen</span> : null}
          <span className={`lb-live${connected ? ' lb-live--on' : ''}`} role="status">
            {connected ? 'Live' : 'Reconnecting'}
          </span>
          <a className="ak-btn ak-btn--ghost" href={theme.urls.site}>
            <Globe size={20} aria-hidden="true" />
            Website
          </a>
          <a className="ak-btn ak-btn--primary" href={theme.urls.portal}>
            <SignIn size={20} aria-hidden="true" />
            Open portal
          </a>
        </>
      )}
    >
      <div className={projector ? 'lb lb--tv' : 'lb'}>
        <header className="lb-head">
          <h1>The Leaderboard</h1>
          <p>{board?.frozen ? 'The board is frozen. It shows the standings from when it froze, and the final results come at the end.' : 'Ranked by points. Ties go to the team that reached the score first.'}</p>
          <div className="lb-rounds" role="group" aria-label="Round">
            <button type="button" aria-pressed="true">
              Round 1
            </button>
            <button type="button" disabled title="Opens after Round 1">
              Final
            </button>
          </div>
        </header>

        <div className="lb-tools">
          <label className="lb-search">
            <MagnifyingGlass size={20} weight="bold" aria-hidden="true" />
            <span className="ak-visually-hidden">Search by name</span>
            <input
              type="search"
              placeholder="Search by name"
              value={search}
              onChange={(event) =>
              {
                setSearch(event.target.value);
                setPage(1);
              }}
            />
          </label>
          <div className="lb-sorts" role="group" aria-label="Sort by">
            {(['points', 'name'] as const).map((key) => (
              <button key={key} type="button" aria-pressed={sort.key === key} onClick={() => choose(key)}>
                {sort.key === key ? (sort.descending ? <ArrowDown size={18} weight="bold" aria-hidden="true" /> : <ArrowUp size={18} weight="bold" aria-hidden="true" />) : <ArrowsDownUp size={18} weight="bold" aria-hidden="true" />}
                {key === 'points' ? 'Points' : 'Name'}
              </button>
            ))}
          </div>
        </div>

        {!board ? (
          <ol className="lb-list" aria-busy="true" aria-label="Loading standings">
            {[0, 1, 2, 3].map((item) => (
              <li key={item} className="lb-item lb-item--skeleton" />
            ))}
          </ol>
        ) : null}

        {board && board.rows.length === 0 ? (
          <InvestigationScene
            title="The case files are still closed"
            body="No points have been scored yet. The first team to solve a step will appear here, and the board updates by itself."
            status="The GCPD is watching"
          />
        ) : null}
        {board && board.rows.length > 0 && shown.length === 0 ? <Notice>No team is called "{search.trim()}".</Notice> : null}

        {visible.length > 0 ? (
          <ol className="lb-list">
            {visible.map((row) => (
              <Item key={row.teamName} row={row} />
            ))}
          </ol>
        ) : null}

        <Pager page={current} pages={pages} onChange={setPage} />
      </div>
    </Shell>
  );
}

// 1ST, 2ND, 3RD, 4TH ... with the winner shown as #1.
function place(rank: number)
{
  if (rank === 1)
  {
    return '#1';
  }

  const lastTwo = rank % 100;
  const suffixes: Record<number, string> = { 1: 'ST', 2: 'ND', 3: 'RD' };
  const suffix = lastTwo >= 11 && lastTwo <= 13 ? 'TH' : suffixes[rank % 10] ?? 'TH';

  return `${rank}${suffix}`;
}

// One standing: four separate cells, as on a tournament results board.
function Item({ row }: { row: Row })
{
  const top = row.rank <= 3 ? ` lb-item--top lb-item--${row.rank}` : '';

  return (
    <li className={`lb-item${top}`}>
      <span className="lb-cell lb-rank">
        <span className="ak-visually-hidden">Rank </span>
        {place(row.rank)}
      </span>
      <p className="lb-cell lb-team" title={row.solved ? `${row.solved} ${row.solved === 1 ? 'challenge' : 'challenges'} solved` : undefined}>
        {row.teamName}
      </p>
      <p className="lb-cell lb-points">
        {row.points}
        <small>PTS</small>
      </p>
      <p className="lb-cell lb-uni">
        <GraduationCap size={22} weight="fill" aria-hidden="true" />
        <span>{row.university || 'Not given'}</span>
      </p>
    </li>
  );
}
