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

// What the waiting scene says.
const bigThings = 'Big things are on the way';
// While the round is running and the organisers are only preparing the next challenges, the old title would sound like the event vanished.
const gettingReady = 'The organisers are getting the next challenges ready';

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
  const pages = Math.max(1, Math.ceil(challenges.length / perPage));
  const cooking = Boolean(round?.preparing);
  const page = Math.min(Math.max(Number(search.get('page')) || 1, 1), pages);
  const visible = challenges.slice((page - 1) * perPage, page * perPage);

  // While an organiser has the cooking page on, nothing else is shown: no heading, no tiles, only the waiting scene.
  if (cooking)
  {
    return (
      <div className="portal-cooking">
        <InvestigationScene title={round?.status === 'running' ? gettingReady : bigThings} />
      </div>
    );
  }

  return (
    <>
      <h1 className="portal-heading">Challenges</h1>

      {round && round.status !== 'running' ? (
        <Notice kind="info">
          {round.status === 'not_started'
            ? 'Round 1 hasn&apos;t started yet. Your challenges will appear here the moment it does, so there is no need to refresh.'
            : round.status === 'paused'
              ? 'The round is paused. Your progress is saved.'
              : 'The round has ended. Thanks for playing.'}
        </Notice>
      ) : null}

      {list.loading && !list.data ? <Spinner /> : null}
      {list.error ? <Notice kind="error">{list.error.message}</Notice> : null}

      {list.data && list.data.length === 0 && !round?.preparing ? (
        <div className="portal-cooking">
          <InvestigationScene title={bigThings} />
        </div>
      ) : null}

      <div className="portal-cards">
        {visible.map((challenge) => (
          <ChallengeCard key={challenge.id} challenge={challenge} />
        ))}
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
