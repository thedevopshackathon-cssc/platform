import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ApiError, unwrap, type Schemas } from '@hackathon/api-client';
import { AppButton, ConfirmDialog, Notice, Spinner, useLoad } from '@hackathon/app-kit';
import { api } from '../api.ts';
import { useSession } from '../session.tsx';
import { InvestigationScene } from '@hackathon/ui';
import { RoundEnded } from '../RoundEnded.tsx';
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
  const [tab, setTab] = useState<'task' | 'story'>('task');
  const [openKey, setOpenKey] = useState(0);
  const [resetOpen, setResetOpen] = useState(false);
  const [resetBusy, setResetBusy] = useState(false);
  const [resetProblem, setResetProblem] = useState('');
  // busy is set while a teammate is the driver of this question: how long until it frees itself, and whether they have gone quiet.
  const [opened, setOpened] = useState<{ id: string; streamUrl: string; problem: string; busy?: { canTakeOver: boolean; secondsLeft: number } } | null>(null);
  const streamUrl = opened?.id === id ? opened.streamUrl : '';
  const openProblem = opened?.id === id ? opened.problem : '';
  const busy = opened?.id === id ? opened.busy : undefined;

  // Hear about the cooking page being switched on or off while this page is open.
  useEffect(() =>
  {
    const timer = window.setInterval(event.reload, 8000);

    return () => window.clearInterval(timer);
  }, [event.reload]);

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
        if (cancelled)
        {
          return;
        }
        if (error instanceof ApiError && error.code === 'challenge_busy')
        {
          setOpened({ id, streamUrl: '', problem: '', busy: { canTakeOver: false, secondsLeft: 0 } });
          return;
        }
        setOpened({ id, streamUrl: '', problem: error instanceof ApiError ? error.message : 'Could not start your server. Try again in a moment.' });
      });

    return () =>
    {
      cancelled = true;
    };
  }, [id, openKey]);

  // One person at a time works on a question. While this page is the driver it reports in every 20 seconds, and gives the
  // question up when it is left; if a teammate took over, it switches to the waiting message.
  useEffect(() =>
  {
    if (!streamUrl)
    {
      return undefined;
    }
    const timer = window.setInterval(() =>
    {
      unwrap(api.client.POST('/challenges/{challengeId}/lock', { params: { path: { challengeId: id } }, body: {} }))
        .then((state) =>
        {
          if (!state.driver)
          {
            setOpened({ id, streamUrl: '', problem: '', busy: { canTakeOver: state.canTakeOver, secondsLeft: state.secondsLeft } });
          }
        })
        .catch(() => undefined);
    }, 20000);

    // Closing the tab or reloading gives the question up too (keepalive lets the request finish while the page goes away).
    const release = () => void api.client.POST('/challenges/{challengeId}/lock/release', { params: { path: { challengeId: id } }, keepalive: true });

    window.addEventListener('pagehide', release);

    return () =>
    {
      window.clearInterval(timer);
      window.removeEventListener('pagehide', release);
      release();
    };
  }, [id, streamUrl]);

  // A teammate is the driver: ask again every 8 seconds and open the question the moment it is free.
  const waiting = Boolean(busy);

  useEffect(() =>
  {
    if (!waiting)
    {
      return undefined;
    }
    const timer = window.setInterval(() =>
    {
      unwrap(api.client.POST('/challenges/{challengeId}/lock', { params: { path: { challengeId: id } }, body: {} }))
        .then((state) =>
        {
          if (state.driver)
          {
            setOpened(null);
            setOpenKey((value) => value + 1);
          }
          else
          {
            setOpened({ id, streamUrl: '', problem: '', busy: { canTakeOver: state.canTakeOver, secondsLeft: state.secondsLeft } });
          }
        })
        .catch(() => undefined);
    }, 8000);

    return () => window.clearInterval(timer);
  }, [id, waiting]);

  const takeOver = async () =>
  {
    try
    {
      const state = await unwrap(api.client.POST('/challenges/{challengeId}/lock', { params: { path: { challengeId: id } }, body: { takeOver: true } }));

      if (state.driver)
      {
        setOpened(null);
        setOpenKey((value) => value + 1);
      }
    }
    catch
    {
      // The next check will try again.
    }
  };

  const resetMachine = async () =>
  {
    setResetBusy(true);
    setResetProblem('');

    try
    {
      await unwrap(api.client.POST('/challenges/{challengeId}/reset', { params: { path: { challengeId: id } } }));
      setResetOpen(false);
      setOpened(null);
      setOpenKey((value) => value + 1);
    }
    catch (error)
    {
      setResetProblem(error instanceof ApiError ? error.message : 'Could not reset your server. Try again in a moment.');
    }
    finally
    {
      setResetBusy(false);
    }
  };

  // The round is over: a team sitting in a challenge sees the same plain line as the list, not the terminal.
  if (event.data?.rounds.find((item) => item.round === 1)?.status === 'ended')
  {
    return <RoundEnded />;
  }

  if (detail.loading && !detail.data)
  {
    return <Spinner />;
  }

  // The cooking page: an organiser has hidden every challenge, so a team that is inside one sees the waiting scene instead.
  if (event.data?.rounds.find((item) => item.round === 1)?.preparing)
  {
    return (
      <div className="portal-cooking">
        <InvestigationScene title="Big things are on the way" />
      </div>
    );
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
    ? 'The round has not started yet. The organisers will start it, and this page opens when they do.'
    : roundStatus === 'paused'
      ? 'The round is paused. Wait for the organisers to resume it.'
      : '';
  const current = challenge.steps.find((step) => step.state !== 'passed' && step.state !== 'skipped');
  const solved = !current;

  return (
    <div className="portal-stage">
      <section className="portal-panel portal-task" aria-label="Task">
        <header className="portal-panel__bar">
          <div className="portal-tabs" role="tablist">
            <button type="button" role="tab" aria-selected={tab === 'task'} className={tab === 'task' ? 'is-on' : ''} onClick={() => setTab('task')}>
              Task
            </button>
            {challenge.story ? (
              <button type="button" role="tab" aria-selected={tab === 'story'} className={tab === 'story' ? 'is-on' : ''} onClick={() => setTab('story')}>
                Story
              </button>
            ) : null}
          </div>
          <span className="portal-meta__score">
            <strong>{challenge.pointsEarned ?? 0}</strong> / {challenge.points} pts
          </span>
        </header>

        <div className="portal-task__body">
          <p className="portal-task__title">
            {tab === 'task' && challenge.story ? (
              <button type="button" className="portal-task__story-link" onClick={() => setTab('story')}>
                Read the story for the background
              </button>
            ) : (
              <span>{challenge.title}</span>
            )}
          </p>

          {closedReason ? <Notice kind="info">{closedReason}</Notice> : null}

          {tab === 'story' && challenge.story ? (
            <p className="portal-story">{challenge.story}</p>
          ) : (
            <QuestionCard
              steps={challenge.steps}
              current={current?.n}
              open={!closedReason && !busy}
              challengeId={id}
              onPassed={() =>
              {
                detail.reload();
                void refresh();
              }}
            />
          )}
        </div>

        <footer className="portal-task__foot">
          <Link to="/challenges" className="portal-back">
            All challenges
          </Link>
          {solved ? <span className="portal-task__solved">All {challenge.stepCount} questions done</span> : null}
        </footer>
      </section>

      {busy ? null : <p className="portal-phone-note">The terminal works best on a laptop or a wide screen.</p>}
      <section className="portal-panel portal-machine" aria-label="Terminal">
        {openProblem && !closedReason ? <Notice kind="error">{openProblem}</Notice> : null}
        {busy && !closedReason ? (
          <div className="portal-busy">
            <h2>A teammate is working on this question</h2>
            <p>{busy.canTakeOver ? 'They seem to have left.' : 'This opens for you when they are done.'}</p>
            <div className="portal-busy__actions">
              <Link className="ak-btn ak-btn--ghost" to="/challenges">
                Choose another question
              </Link>
              {busy.canTakeOver ? (
                <AppButton type="button" onClick={() => void takeOver()}>
                  Take over
                </AppButton>
              ) : null}
            </div>
          </div>
        ) : null}
        {streamUrl ? (
          <TerminalView
            streamUrl={streamUrl}
            extra={closedReason ? null : (
              <button type="button" className="portal-reset" onClick={() => setResetOpen(true)}>
                Reset server
              </button>
            )}
          />
        ) : openProblem || closedReason || busy ? null : <div className="ak-center"><Spinner label="Starting your server" /></div>}
      </section>

      <ConfirmDialog
        open={resetOpen}
        title="Reset this server?"
        confirmLabel="Reset server"
        busy={resetBusy}
        onConfirm={() => void resetMachine()}
        onCancel={() => setResetOpen(false)}
      >
        <p>The server goes back to how it was at the start, and everything you changed on it is lost. Questions you already got right keep their points, but later questions may need your earlier fixes again.</p>
        {resetProblem ? <Notice kind="error">{resetProblem}</Notice> : null}
      </ConfirmDialog>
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

// How long the "Correct" message stays before the Next button works, so the answer registers.
const nextDelayMs = 2500;

// One question at a time, with a segment for every step. The learner checks the answer and moves on by choice.
function QuestionCard({
  steps,
  current,
  open,
  challengeId,
  onPassed,
}: QuestionCardProps)
{
  const [viewing, setViewing] = useState<number | null>(null);
  const [justPassed, setJustPassed] = useState<number | null>(null);
  const [confirmSkip, setConfirmSkip] = useState(false);
  const [skipBusy, setSkipBusy] = useState(false);
  const [skipProblem, setSkipProblem] = useState('');
  const shownNumber = viewing ?? current ?? steps.length;
  const step = steps.find((item) => item.n === shownNumber) ?? steps[0];

  if (!step)
  {
    return null;
  }

  const active = open && step.state !== 'passed' && current === step.n && justPassed !== step.n;
  const following = steps.find((item) => item.n === step.n + 1);

  const skip = async () =>
  {
    setSkipBusy(true);
    setSkipProblem('');

    try
    {
      await unwrap(api.client.POST('/challenges/{challengeId}/steps/{stepNumber}/skip', { params: { path: { challengeId, stepNumber: step.n } } }));
      setConfirmSkip(false);
      setViewing(null);
      onPassed();
    }
    catch (error)
    {
      setSkipProblem(error instanceof ApiError ? error.message : 'Could not skip this question.');
    }
    finally
    {
      setSkipBusy(false);
    }
  };

  const goTo = (number: number) =>
  {
    setJustPassed(null);
    setViewing(number === current ? null : number);
  };

  return (
    <div className="portal-question">
      <p className="portal-question__count">
        Question {step.n} of {steps.length}
      </p>
      <div className="portal-segments portal-segments--steps" role="group" aria-label="Questions">
        {steps.map((item) => 
{
          const done = item.state === 'passed';
          const skipped = item.state === 'skipped';
          const reachable = done || skipped || item.n === current;

          return (
            <button
              key={item.n}
              type="button"
              className={`${done ? 'is-done ' : ''}${skipped ? 'is-skipped ' : ''}${item.n === step.n ? 'is-shown' : ''}`}
              disabled={!reachable}
              aria-label={`Question ${item.n}${done ? ', done' : skipped ? ', skipped' : ''}`}
              aria-current={item.n === step.n ? 'step' : undefined}
              onClick={() => goTo(item.n)}
            />
          );
        })}
      </div>

      <StepView
        key={step.n}
        step={step}
        active={active}
        celebrate={justPassed === step.n}
        last={!following}
        challengeId={challengeId}
        onPassed={() =>
        {
          // Stay on this question until the learner chooses to move on.
          setViewing(step.n);
          setJustPassed(step.n);
          onPassed();
        }}
        onNext={() => (following ? goTo(following.n) : undefined)}
        onSkip={() => setConfirmSkip(true)}
      />

      <ConfirmDialog
        open={confirmSkip}
        title="Skip this question?"
        confirmLabel="Skip question"
        busy={skipBusy}
        onConfirm={() => void skip()}
        onCancel={() => setConfirmSkip(false)}
      >
        <p>You will not get the {step.weight} {step.weight === 1 ? 'point' : 'points'} for it. You cannot come back to answer it.</p>
        {skipProblem ? <Notice kind="error">{skipProblem}</Notice> : null}
      </ConfirmDialog>
    </div>
  );
}

type StepViewProps = {
  step: Step;
  active: boolean;
  // True right after the learner got this one right.
  celebrate: boolean;
  last: boolean;
  challengeId: string;
  onPassed: () => void;
  onNext: () => void;
  onSkip: () => void;
};

function StepView({
  step,
  active,
  celebrate,
  last,
  challengeId,
  onPassed,
  onNext,
  onSkip,
}: StepViewProps)
{
  const [answer, setAnswer] = useState('');
  const [feedback, setFeedback] = useState<Feedback | null>(null);
  const [busy, setBusy] = useState(false);
  const [ready, setReady] = useState(false);
  const passed = step.state === 'passed';

  // The Next button wakes up a moment after a correct answer.
  useEffect(() =>
  {
    if (!celebrate)
    {
      return undefined;
    }

    const timer = window.setTimeout(() => setReady(true), nextDelayMs);

    return () => window.clearTimeout(timer);
  }, [celebrate]);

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

      if (result.passed)
      {
        onPassed();
      }
      else
      {
        setFeedback({ passed: false, message: step.kind === 'do' ? 'Not yet. The server still needs work. Try again.' : 'Not quite. Look at the terminal output again.' });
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

  const points = `${step.weight} ${step.weight === 1 ? 'point' : 'points'}`;

  return (
    <div className="portal-step" aria-live="polite">
      <p className="portal-step__prompt">{step.prompt}</p>

      {celebrate ? (
        <div className="portal-correct">
          <p className="portal-correct__title">Correct. +{points}</p>
          <div className="portal-correct__row">
            {last ? (
              <Link className="ak-btn ak-btn--primary" to="/challenges">
                Back to challenges
              </Link>
            ) : (
              <AppButton disabled={!ready} onClick={onNext}>
                Next question
              </AppButton>
            )}
            {!ready ? <span className="portal-correct__wait" aria-hidden="true" /> : null}
          </div>
        </div>
      ) : null}

      {step.state === 'skipped' && !celebrate ? (
        <div>
          <p className="portal-step__skipped">Skipped. This question gives no points.</p>
          {!last ? (
            <AppButton variant="ghost" className="ak-btn--small" onClick={onNext}>
              Next question
            </AppButton>
          ) : null}
        </div>
      ) : null}

      {passed && !celebrate ? (
        <div className="portal-correct portal-correct--old">
          <p className="portal-correct__title">Done. +{points}</p>
          {!last ? (
            <AppButton variant="ghost" className="ak-btn--small" onClick={onNext}>
              Next question
            </AppButton>
          ) : null}
        </div>
      ) : null}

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
            <p className="portal-hint">Make the change in the terminal, then press Check.</p>
          )}
          <div className="portal-step__row">
            <AppButton type="submit" busy={busy} disabled={step.kind === 'answer' && answer === ''}>
              Check answer
            </AppButton>
            <span className="portal-step__points">{points}</span>
          </div>
          <button type="button" className="portal-skip" onClick={onSkip}>
            Skip this question
          </button>
          <span className={`portal-feedback${feedback ? ' portal-feedback--fail' : ''}`} role="status">
            {feedback?.message}
          </span>
        </form>
      ) : null}
    </div>
  );
}
