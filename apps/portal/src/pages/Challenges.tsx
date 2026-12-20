import { useEffect } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { unwrap, type Schemas } from '@hackathon/api-client';
import { Badge, Notice, Pager, Spinner, openEventStream, useLoad } from '@hackathon/app-kit';
import { InvestigationScene } from '@hackathon/ui';
import { api } from '../api.ts';

type Summary = Schemas['ChallengeSummary'];

// The page shows this many challenges at once.
const perPage = 4;

const trackNames: Record<string, string> = {
  linux: 'Linux',
  docker: 'Docker',
  kubernetes: 'Kubernetes',
  cicd: 'CI/CD',
  networking: 'Networking',
  incident: 'Incident triage',
};

// What a locked tile says.
const bigThings = 'Big things are on the way';

export function Challenges()
{
  const [search, setSearch] = useSearchParams();
  const list = useLoad(() => unwrap(api.client.GET('/challenges')), []);
  const event = useLoad(() => unwrap(api.client.GET('/event')), []);

  // New challenges appear without a refresh when an organiser releases them.
  useEffect(() =>
  {
    const reload = () =>
    {
      list.reload();
      event.reload();
    };

    return openEventStream('/api/v1/events', { release: reload, round: reload }, (connected) =>
    {
      if (connected)
      {
        reload();
      }
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const round = event.data?.rounds.find((item) => item.round === 1);
  // Easy ones first, then medium and hard, each group by title.
  const order = { easy: 0, medium: 1, hard: 2 } as const;
  const challenges = [...(list.data ?? [])].sort((
    left,
    right,
  ) => order[left.difficulty] - order[right.difficulty] || left.title.localeCompare(right.title));
  // Every challenge of the round that is not open yet gets a locked tile after the open ones, so the page always shows the whole round.
  const lockedCount = Math.max(0, (round?.challengeCount ?? 0) - challenges.length);
  const tiles: ({ kind: 'open'; challenge: Summary } | { kind: 'locked'; key: string })[] = [
    ...challenges.map((challenge) => ({ kind: 'open' as const, challenge })),
    ...Array.from({ length: lockedCount }, (
      blank,
      index,
    ) => ({ kind: 'locked' as const, key: `locked-${index}` })),
  ];
  const pages = Math.max(1, Math.ceil(tiles.length / perPage));
  const cooking = Boolean(round?.preparing);
  const page = Math.min(Math.max(Number(search.get('page')) || 1, 1), pages);
  const visible = tiles.slice((page - 1) * perPage, page * perPage);

  // While an organiser has the cooking page on, nothing else is shown: no heading, no tiles, only the waiting scene.
  if (cooking)
  {
    return (
      <div className="portal-cooking">
        <InvestigationScene title={bigThings} />
      </div>
    );
  }

  return (
    <>
      <h1 className="portal-heading">Challenges</h1>

      {round && round.status !== 'running' ? (
        <Notice kind="info">
          {round.status === 'not_started' ? 'The round has not started yet.' : round.status === 'paused' ? 'The round is paused.' : 'The round has ended.'}
        </Notice>
      ) : null}

      {list.loading && !list.data ? <Spinner /> : null}
      {list.error ? <Notice kind="error">{list.error.message}</Notice> : null}

      <div className="portal-cards">
        {visible.map((tile) => (tile.kind === 'open' ? (
          <ChallengeCard key={tile.challenge.id} challenge={tile.challenge} />
        ) : (
          <div key={tile.key} className="portal-card portal-card--locked">
            <InvestigationScene compact title={bigThings} />
          </div>
        )))}
      </div>

      <Pager page={page} pages={pages} onChange={(next) => setSearch(next === 1 ? {} : { page: String(next) })} />
    </>
  );
}

function ChallengeCard({ challenge }: { challenge: Summary })
{
  const done = challenge.stepsPassed >= challenge.stepCount;
  const started = challenge.stepsPassed > 0;

  return (
    <Link className={`portal-card${done ? ' portal-card--done' : ''}`} to={`/challenges/${challenge.id}`}>
      <div className="portal-card__top">
        <span className="portal-card__track">{trackNames[challenge.track] ?? challenge.track}</span>
        <Badge tone={challenge.difficulty}>{challenge.difficulty}</Badge>
      </div>
      <h2 className="portal-card__title">{challenge.title}</h2>
      <div className="portal-card__foot">
        <div
          className="portal-segments"
          role="progressbar"
          aria-valuemin={0}
          aria-valuemax={challenge.stepCount}
          aria-valuenow={challenge.stepsPassed}
          aria-label="Steps done"
        >
          {Array.from({ length: challenge.stepCount }, (
            _unused,
            position,
          ) => (
            <span key={position} className={position < challenge.stepsPassed ? 'is-done' : ''} />
          ))}
        </div>
        <p className="portal-card__score">
          <strong>{challenge.pointsEarned ?? 0}</strong> / {challenge.points} pts
          <span className="portal-card__state">{done ? 'Solved' : started ? 'In progress' : 'Not started'}</span>
        </p>
      </div>
    </Link>
  );
}
