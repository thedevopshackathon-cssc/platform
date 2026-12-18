import { useState } from 'react';
import { ApiError, unwrap } from '@hackathon/api-client';
import { AppButton, Badge, Notice, PageHead, Panel, Spinner, formatTime, useLoad } from '@hackathon/app-kit';
import { api } from './api.ts';

type Action = 'start' | 'pause' | 'resume' | 'end' | 'freeze' | 'unfreeze';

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
    if (action === 'end' && !window.confirm('End round 1? Nobody can play after this.'))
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
      <PageHead eyebrow="Organiser" title="Round 1" lead="Start, pause and end the round. Nothing here runs on a timer." />
      {message ? <Notice kind="error">{message}</Notice> : null}
      {event.loading && !event.data ? <Spinner /> : null}
      {round ? (
        <Panel title="Control">
          <p className="admin-state">
            <Badge tone={statusTone[round.status]}>{statusText[round.status]}</Badge>
            {round.startedAt ? <span className="admin-muted"> started {formatTime(round.startedAt)}</span> : null}
            {round.frozen ? <Badge tone="warning">Leaderboard frozen</Badge> : null}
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
        </Panel>
      ) : null}
    </>
  );
}
