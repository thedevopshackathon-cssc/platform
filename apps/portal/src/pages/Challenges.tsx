import { useEffect } from 'react';
import { Link } from 'react-router-dom';
import { unwrap, type Schemas } from '@hackathon/api-client';
import { Badge, Notice, PageHead, Panel, Spinner, Stat, openEventStream, useLoad } from '@hackathon/app-kit';
import { useSession } from '../session.tsx';
import { api } from '../api.ts';

type Summary = Schemas['ChallengeSummary'];

const trackNames: Record<string, string> = {
  linux: 'Linux',
  docker: 'Docker',
  kubernetes: 'Kubernetes',
  cicd: 'CI/CD',
  networking: 'Networking',
  incident: 'Incident triage',
};

export function Challenges()
{
  const { me } = useSession();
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
  const solved = challenges.filter((item) => item.stepsPassed >= item.stepCount).length;
  const stepsDone = challenges.reduce((
    sum,
    item,
  ) => sum + item.stepsPassed, 0);
  const stepsTotal = challenges.reduce((
    sum,
    item,
  ) => sum + item.stepCount, 0);

  return (
    <>
      <PageHead
        eyebrow={me?.team.name ?? 'Round 1'}
        title="Challenges"
        lead="Fix each broken server. Only released challenges are listed, and new ones appear here by themselves."
      />

      <div className="ak-stats">
        <Stat label="Points" value={me?.totalPoints ?? 0} />
        <Stat label="Rank" value={me?.rank ? `#${me.rank}` : '-'} tone="plain" />
        <Stat label="Solved" value={`${solved}/${challenges.length}`} tone="plain" note="challenges" />
        <Stat label="Steps" value={`${stepsDone}/${stepsTotal}`} tone="plain" note="across all challenges" />
      </div>

      {round && round.status !== 'running' ? (
        <Notice kind="info">
          {round.status === 'not_started' ? 'The round has not started yet.' : round.status === 'paused' ? 'The round is paused.' : 'The round has ended.'}
        </Notice>
      ) : null}

      {list.loading && !list.data ? <Spinner /> : null}
      {list.error ? <Notice kind="error">{list.error.message}</Notice> : null}

      {list.data && list.data.length === 0 ? (
        <Panel>
          <p>Nothing is open yet. Challenges open when the organisers release them.</p>
        </Panel>
      ) : null}

      <div className="portal-cards">
        {challenges.map((challenge) => (
          <ChallengeCard key={challenge.id} challenge={challenge} />
        ))}
      </div>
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
