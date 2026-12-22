import { useState } from 'react';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Badge, Notice, PageHead, Panel, Spinner, formatTime, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

type Action = 'start' | 'pause' | 'resume' | 'end' | 'freeze' | 'unfreeze' | 'prepare' | 'reveal' | 'reset';

const statusText = { not_started: 'Not started', running: 'Running', paused: 'Paused', ended: 'Ended' } as const;
const statusTone = { not_started: 'neutral', running: 'success', paused: 'warning', ended: 'error' } as const;

export function RoundsTab()
{
  const event = useLoad(() => unwrap(api.client.GET('/event')), []);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState('');
  const round = event.data?.rounds.find((item) => item.round === 1);

  const act = async (action: Action) =>
  {
    // Starting and ending cannot be taken back, and freezing hides the standings from everyone, so each asks first.
    const question = {
      start: 'Start Round 1 for every team now?',
      end: 'End Round 1? Nobody can play after this.',
      freeze: 'Freeze the leaderboard? Everyone sees the standings from this moment until you unfreeze it.',
      reset:
        round?.status === 'running' || round?.status === 'paused'
          ? 'Round 1 is running. Reset it to "not started" anyway? Teams stop playing now. Teams and scores are kept.'
          : 'Reset Round 1 to "not started"? Teams and scores are kept.',
    }[action as 'start' | 'end' | 'freeze' | 'reset'];

    if (question && !window.confirm(question))
    {
      return;
    }

    setBusy(action);
    setMessage('');

    try
    {
      await unwrap(api.client.POST('/admin/rounds/{round}/{action}', { params: { path: { round: 1, action } } }));
      event.reload();
    }
    catch (error)
    {
      setMessage(error instanceof ApiError ? error.message : 'That did not work.');
    }
    finally
    {
      setBusy('');
    }
  };

  const button = (
    action: Action,
    label: string,
    enabled: boolean,
    variant: 'primary' | 'ghost' | 'danger' = 'primary',
  ) => (
    <AppButton variant={variant} disabled={!enabled} busy={busy === action} onClick={() => void act(action)}>
      {label}
    </AppButton>
  );

  return (
    <>
      <PageHead title="Round 1" lead="Start, pause and end the round. It also freezes the leaderboard and ends by itself when time runs out." />
      {message ? <Notice kind="error">{message}</Notice> : null}
      {event.loading && !event.data ? <Spinner /> : null}
      {round ? (
        <Panel title="Control">
          <p className="admin-state">
            <Badge tone={statusTone[round.status]}>{statusText[round.status]}</Badge>
            {round.startedAt ? <span className="admin-muted"> started {formatTime(round.startedAt)}</span> : null}
            {round.frozen ? <Badge tone="warning">Leaderboard frozen</Badge> : null}
            {round.preparing ? <Badge tone="warning">Challenges hidden</Badge> : null}
          </p>
          <div className="admin-actions">
            {button('start', 'Start round', round.status === 'not_started')}
            {button('pause', 'Pause', round.status === 'running', 'ghost')}
            {button('resume', 'Resume', round.status === 'paused')}
            {button('end', 'End round', round.status === 'running' || round.status === 'paused', 'danger')}
          </div>
          <div className="admin-actions admin-actions--second">
            {button('freeze', 'Freeze leaderboard', !round.frozen, 'ghost')}
            {button('unfreeze', 'Unfreeze', round.frozen, 'ghost')}
          </div>
          <p className="admin-muted admin-actions__note">
            Hiding the challenges takes every challenge off the teams&apos; screens, the open ones too, and shows only a waiting message. Show them again and
            everything comes back exactly as it was. Nobody loses progress.
          </p>
          <div className="admin-actions admin-actions--second">
            {button('prepare', 'Hide all challenges (waiting screen)', !round.preparing, 'ghost')}
            {button('reveal', 'Show the challenges again', Boolean(round.preparing))}
          </div>
          <p className="admin-muted admin-actions__note">Reset puts the round back to not started, so you can run it again. Teams and scores are kept.</p>
          <div className="admin-actions admin-actions--second">
            {button('reset', 'Reset round', round.status !== 'not_started' || round.frozen || Boolean(round.preparing), 'danger')}
          </div>
        </Panel>
      ) : null}
    </>
  );
}
