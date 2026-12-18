import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { AppButton, Badge, Notice, Spinner, useLoad } from '@hackathon/app-kit';
import { api } from '../api.ts';
import { useSession } from '../session.tsx';
import { TerminalView } from '../Terminal.tsx';

type Step = Schemas['StepView'];

type Feedback = {
  passed: boolean;
  message: string;
};

export function ChallengePage()
{
  const { id = '' } = useParams();
  const { refresh } = useSession();
  const event = useLoad(() => unwrap(api.client.GET('/event')), []);
  const detail = useLoad(() => unwrap(api.client.GET('/challenges/{challengeId}', { params: { path: { challengeId: id } } })), [id]);
  const [opened, setOpened] = useState<{ id: string; streamUrl: string; problem: string } | null>(null);
  const streamUrl = opened?.id === id ? opened.streamUrl : '';
  const openProblem = opened?.id === id ? opened.problem : '';

  // Start (or rejoin) the team's machine for this challenge.
  useEffect(() =>
  {
    let cancelled = false;

    unwrap(api.client.POST('/challenges/{challengeId}/open', { params: { path: { challengeId: id } } }))
      .then((session) =>
      {
        if (!cancelled)
        {
          setOpened({ id, streamUrl: session.streamUrl, problem: '' });
        }
      })
      .catch((error: unknown) =>
      {
        if (!cancelled)
        {
          setOpened({ id, streamUrl: '', problem: error instanceof ApiError ? error.message : 'Could not start the machine.' });
        }
      });

    return () =>
    {
      cancelled = true;
    };
  }, [id]);

  if (detail.loading && !detail.data)
  {
    return <Spinner />;
  }

  if (detail.error || !detail.data)
  {
    return (
      <>
        <Notice kind="error">{detail.error instanceof ApiError && detail.error.status === 404 ? 'That challenge is not open (yet).' : 'Could not load the challenge.'}</Notice>
        <Link to="/challenges">Back to challenges</Link>
      </>
    );
  }

  const challenge = detail.data;
  const roundStatus = event.data?.rounds.find((item) => item.round === 1)?.status ?? 'running';
  const closedReason = roundStatus === 'not_started'
    ? 'The round has not started yet. The organisers start it from the admin app. Come back when it begins.'
    : roundStatus === 'paused'
      ? 'The round is paused. Wait for the organisers to resume it.'
      : roundStatus === 'ended'
        ? 'The round has ended.'
        : '';
  const current = challenge.steps.find((step) => step.state !== 'passed' && step.state !== 'skipped');
  const solved = !current;

  return (
    <div className="portal-challenge">
      <div className="portal-challenge__steps">
        <Link to="/challenges" className="portal-back">
          Challenges
        </Link>
        <h1 className="ak-title portal-challenge__title">{challenge.title}</h1>
        <p className="portal-meta">
          <Badge tone={challenge.difficulty}>{challenge.difficulty}</Badge>
          <span className="portal-meta__score">
            <strong>{challenge.pointsEarned ?? 0}</strong> / {challenge.points} pts
          </span>
        </p>
        {challenge.story ? <p className="ak-lead">{challenge.story}</p> : null}

        {closedReason ? <Notice kind="info">{closedReason}</Notice> : null}
        {solved ? <Notice kind="success">Challenge solved. All {challenge.stepCount} steps are done.</Notice> : null}

        <ol className="portal-steps">
          {challenge.steps.map((step) => (
            <StepItem
              key={step.n}
              step={step}
              total={challenge.steps.length}
              active={current?.n === step.n && !closedReason}
              challengeId={id}
              onPassed={() =>
              {
                detail.reload();
                void refresh();
              }}
            />
          ))}
        </ol>
      </div>

      <div className="portal-challenge__terminal">
        {openProblem && !closedReason ? <Notice kind="error">{openProblem}</Notice> : null}
        {streamUrl ? <TerminalView streamUrl={streamUrl} /> : openProblem || closedReason ? null : <Spinner label="Starting your machine" />}
        <p className="portal-hint">Tip: inside the terminal, nano, Tab completion and the arrow keys work.</p>
      </div>
    </div>
  );
}

type StepItemProps = {
  step: Step;
  total: number;
  active: boolean;
  challengeId: string;
  onPassed: () => void;
};

function StepItem({
  step,
  total,
  active,
  challengeId,
  onPassed,
}: StepItemProps)
{
  const [answer, setAnswer] = useState('');
  const [feedback, setFeedback] = useState<Feedback | null>(null);
  const [busy, setBusy] = useState(false);
  const passed = step.state === 'passed';
  const locked = !passed && !active;

  const check = async () =>
  {
    setBusy(true);
    setFeedback(null);

    try
    {
      const result = await unwrap(api.client.POST('/challenges/{challengeId}/steps/{stepNumber}/verify', {
        params: { path: { challengeId, stepNumber: step.n } },
        body: step.kind === 'answer' ? { answer } : undefined,
      }));

      setFeedback({ passed: result.passed, message: result.passed ? 'Correct.' : step.kind === 'do' ? 'Not yet. Check the machine and try again.' : 'Not quite. Look at the machine again.' });

      if (result.passed)
      {
        onPassed();
      }
    }
    catch (error)
    {
      setFeedback({ passed: false, message: error instanceof ApiError ? error.message : 'Could not reach the server.' });
    }
    finally
    {
      setBusy(false);
    }
  };

  return (
    <li className={`portal-step${passed ? ' portal-step--done' : ''}${active ? ' portal-step--active' : ''}${locked ? ' portal-step--locked' : ''}`} aria-current={active ? 'step' : undefined}>
      <div className="portal-step__head">
        <span className="portal-step__node" aria-hidden="true">
          {passed ? '✓' : step.n}
        </span>
        <span className="portal-step__count">
          Question {step.n} of {total}
        </span>
        <span className="portal-step__points">{passed ? `+${step.weight}` : `${step.weight} ${step.weight === 1 ? 'pt' : 'pts'}`}</span>
      </div>

      {locked ? <p className="portal-step__locked">Locked until the steps before it are done.</p> : <p className="portal-step__prompt">{step.prompt}</p>}

      {active ? (
        <form
          className="portal-step__form"
          onSubmit={(event) =>
          {
            event.preventDefault();
            void check();
          }}
        >
          {step.kind === 'answer' ? (
            step.options && step.options.length > 0 ? (
              <fieldset className="portal-options">
                <legend className="ak-visually-hidden">Choose an answer</legend>
                {step.options.map((option) => (
                  <label key={option} className="portal-option">
                    <input type="radio" name={`step-${step.n}`} value={option} checked={answer === option} onChange={() => setAnswer(option)} />
                    <span>{option}</span>
                  </label>
                ))}
              </fieldset>
            ) : (
              <input className="ak-input" aria-label="Your answer" value={answer} onChange={(event) => setAnswer(event.target.value)} autoComplete="off" spellCheck={false} />
            )
          ) : (
            <p className="portal-hint">Make the change in the terminal, then press Verify.</p>
          )}
          <AppButton type="submit" busy={busy} disabled={step.kind === 'answer' && answer === ''}>
            {step.kind === 'answer' ? 'Check answer' : 'Verify'}
          </AppButton>
          <span className={`portal-feedback${feedback ? (feedback.passed ? ' portal-feedback--pass' : ' portal-feedback--fail') : ''}`} role="status">
            {feedback?.message}
          </span>
        </form>
      ) : null}

    </li>
  );
}
