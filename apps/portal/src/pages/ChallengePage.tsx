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
        {challenge.story ? (
          <details className="portal-story" open={challenge.pointsEarned === 0 || challenge.pointsEarned === undefined}>
            <summary>The story</summary>
            <p>{challenge.story}</p>
          </details>
        ) : null}

        {closedReason ? <Notice kind="info">{closedReason}</Notice> : null}
        {solved ? <Notice kind="success">Challenge solved. All {challenge.stepCount} steps are done.</Notice> : null}

        <QuestionCard
          steps={challenge.steps}
          current={current?.n}
          open={!closedReason}
          challengeId={id}
          onPassed={() =>
          {
            detail.reload();
            void refresh();
          }}
        />
      </div>

      <div className="portal-challenge__terminal">
        {openProblem && !closedReason ? <Notice kind="error">{openProblem}</Notice> : null}
        {streamUrl ? <TerminalView streamUrl={streamUrl} /> : openProblem || closedReason ? null : <Spinner label="Starting your machine" />}
        <p className="portal-hint">Tip: inside the terminal, nano, Tab completion and the arrow keys work.</p>
      </div>
    </div>
  );
}

type QuestionCardProps = {
  steps: Step[];
  // The first step not done yet, if any.
  current: number | undefined;
  // False while the round is closed.
  open: boolean;
  challengeId: string;
  onPassed: () => void;
};

// One question at a time, with a segment for every step. Finished steps can be revisited, later ones stay locked.
function QuestionCard({
  steps,
  current,
  open,
  challengeId,
  onPassed,
}: QuestionCardProps)
{
  const [viewing, setViewing] = useState<number | null>(null);
  const shownNumber = viewing ?? current ?? steps.length;
  const step = steps.find((item) => item.n === shownNumber) ?? steps[0];

  if (!step)
  {
    return null;
  }

  const passed = step.state === 'passed';
  const active = open && current === step.n;
  const following = steps.find((item) => item.n === step.n + 1);

  return (
    <section className="portal-question" aria-label="Question">
      <p className="portal-question__count">
        Question {step.n} of {steps.length}
      </p>
      <div className="portal-segments portal-segments--steps" role="group" aria-label="Questions">
        {steps.map((item) => 
{
          const done = item.state === 'passed';
          const reachable = done || item.n === current;

          return (
            <button
              key={item.n}
              type="button"
              className={`${done ? 'is-done ' : ''}${item.n === step.n ? 'is-shown' : ''}`}
              disabled={!reachable}
              aria-label={`Question ${item.n}${done ? ', done' : ''}`}
              aria-current={item.n === step.n ? 'step' : undefined}
              onClick={() => setViewing(item.n === current ? null : item.n)}
            />
          );
        })}
      </div>

      <StepView
        key={step.n}
        step={step}
        active={active}
        challengeId={challengeId}
        onPassed={() =>
        {
          setViewing(null);
          onPassed();
        }}
      />

      {passed && following ? (
        <div className="portal-question__foot">
          <AppButton variant="ghost" className="ak-btn--small" onClick={() => setViewing(following.n === current ? null : following.n)}>
            Next question
          </AppButton>
        </div>
      ) : null}
    </section>
  );
}

type StepViewProps = {
  step: Step;
  active: boolean;
  challengeId: string;
  onPassed: () => void;
};

function StepView({
  step,
  active,
  challengeId,
  onPassed,
}: StepViewProps)
{
  const [answer, setAnswer] = useState('');
  const [feedback, setFeedback] = useState<Feedback | null>(null);
  const [busy, setBusy] = useState(false);
  const passed = step.state === 'passed';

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
    <div className="portal-step" aria-live="polite">
      <p className="portal-step__prompt">{step.prompt}</p>

      {passed ? <p className="portal-step__done">Done, +{step.weight} {step.weight === 1 ? 'point' : 'points'}</p> : null}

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
              <input className="ak-input" aria-label="Your answer" placeholder="Type your answer" value={answer} onChange={(event) => setAnswer(event.target.value)} autoComplete="off" spellCheck={false} />
            )
          ) : (
            <p className="portal-hint">Make the change in the terminal, then press Verify.</p>
          )}
          <div className="portal-step__row">
            <AppButton type="submit" busy={busy} disabled={step.kind === 'answer' && answer === ''}>
              {step.kind === 'answer' ? 'Check answer' : 'Verify'}
            </AppButton>
            <span className="portal-step__points">{step.weight} {step.weight === 1 ? 'pt' : 'pts'}</span>
          </div>
          <span className={`portal-feedback${feedback ? (feedback.passed ? ' portal-feedback--pass' : ' portal-feedback--fail') : ''}`} role="status">
            {feedback?.message}
          </span>
        </form>
      ) : null}
    </div>
  );
}
