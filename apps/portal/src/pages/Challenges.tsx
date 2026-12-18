import { useEffect } from 'react';
import { Link } from 'react-router-dom';
import { unwrap, type Schemas } from '@hackathon/api-client';
import { Badge, Notice, Panel, Spinner, openEventStream, useLoad } from '@hackathon/app-kit';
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

  return (
    <>
      <h1 className="ak-title">Challenges</h1>
      <p className="ak-lead">Fix each broken server. Only released challenges are listed, and new ones appear here by themselves.</p>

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
        {(list.data ?? []).map((challenge) => (
          <ChallengeCard key={challenge.id} challenge={challenge} />
        ))}
      </div>
    </>
  );
}

function ChallengeCard({ challenge }: { challenge: Summary })
{
  const done = challenge.stepsPassed >= challenge.stepCount;

  return (
    <Link className="portal-card" to={`/challenges/${challenge.id}`}>
      <div className="portal-card__top">
        <Badge tone={challenge.difficulty}>{challenge.difficulty}</Badge>
        <span className="portal-card__track">{trackNames[challenge.track] ?? challenge.track}</span>
      </div>
      <h2 className="portal-card__title">{challenge.title}</h2>
      <div className="portal-card__bar" role="progressbar" aria-valuemin={0} aria-valuemax={challenge.stepCount} aria-valuenow={challenge.stepsPassed} aria-label="Steps done">
        <span style={{ width: `${Math.round((challenge.stepsPassed / Math.max(challenge.stepCount, 1)) * 100)}%` }} />
      </div>
      <div className="portal-card__foot">
        <span>
          {challenge.stepsPassed} of {challenge.stepCount} steps
        </span>
        <span>
          {done ? <Badge tone="success">Solved</Badge> : null} {challenge.pointsEarned ?? 0} / {challenge.points} pts
        </span>
      </div>
    </Link>
  );
}
