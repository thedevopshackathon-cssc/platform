import { useEffect, useState } from 'react';
import { Trophy } from '@phosphor-icons/react';
import type { Schemas } from '@hackathon/api-client';
import { Countdown } from '@hackathon/ui';
import { Shell, Spinner } from '@hackathon/app-kit';

type EventFacts = Schemas['PublicEvent'];
type Round = EventFacts['rounds'][number];

// How often the screen asks the server again, in milliseconds. The numbers tick on their own in between.
const refreshEvery = 10000;

const units = { days: 'Days', hours: 'Hours', minutes: 'Minutes', seconds: 'Seconds' };

// A moment as readable local text, such as "Sat 6 Mar, 12:30".
function readable(iso: string)
{
  return new Date(iso).toLocaleString(undefined, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
}

// The round to show: the first one that has not ended, otherwise the last.
function pickRound(rounds: Round[]): Round
{
  return rounds.find((round) => round.status !== 'ended') ?? rounds[rounds.length - 1]!;
}

// The venue screen at /countdown: how long until the round starts, or how long is left in it. It follows the server's
// clock, not this computer's, so a projector with the wrong time still shows the right numbers.
export function CountdownScreen()
{
  const [facts, setFacts] = useState<EventFacts | null>(null);
  const [offsetMs, setOffsetMs] = useState(0);
  const [failed, setFailed] = useState(false);

  useEffect(() =>
  {
    let stopped = false;

    const load = async () =>
    {
      try
      {
        const response = await fetch('/api/v1/event', { cache: 'no-store' });
        const body = (await response.json()) as EventFacts;
        if (stopped)
        {
          return;
        }
        setFacts(body);
        setOffsetMs(body.serverTime ? Date.parse(body.serverTime) - Date.now() : 0);
        setFailed(false);
      }
      catch
      {
        setFailed(true);
      }
    };

    void load();
    const timer = window.setInterval(() => void load(), refreshEvery);

    return () =>
    {
      stopped = true;
      window.clearInterval(timer);
    };
  }, []);

  return (
    <Shell
      app="Countdown"
      wide
      actions={(
        <a className="ak-btn ak-btn--ghost" href="/">
          <Trophy size={20} aria-hidden="true" />
          Leaderboard
        </a>
      )}
    >
      <div className="clock">
        {!facts ? (failed ? <p className="clock__note">Cannot reach the server. Trying again.</p> : <Spinner />) : <Face facts={facts} offsetMs={offsetMs} />}
        {facts && failed ? <p className="clock__note">Connection lost. The numbers may be a few seconds behind.</p> : null}
      </div>
    </Shell>
  );
}

function Face({ facts, offsetMs }: { facts: EventFacts; offsetMs: number })
{
  const round = pickRound(facts.rounds);
  const name = `Round ${round.round}`;
  const builtAtIso = facts.serverTime ?? new Date().toISOString();

  if (round.status === 'ended')
  {
    return (
      <>
        <h1 className="clock__title">{name} has ended</h1>
        <p className="clock__note">Thank you, teams. The results are on the leaderboard.</p>
      </>
    );
  }

  if (round.status === 'not_started')
  {
    if (!round.plannedStartAt)
    {
      return <h1 className="clock__title">{name} will start soon</h1>;
    }

    return (
      <Countdown
        size="large"
        showLabels
        show={['days', 'hours', 'minutes', 'seconds']}
        targets={[{ id: 'start', iso: round.plannedStartAt, label: `${name} starts in`, display: readable(round.plannedStartAt) }]}
        builtAtIso={builtAtIso}
        units={units}
        endedText={`${name} starts any moment now`}
        clockOffsetMs={offsetMs}
      />
    );
  }

  if (!round.endsAt)
  {
    return <h1 className="clock__title">{name} is running</h1>;
  }

  const paused = round.status === 'paused';

  return (
    <>
      <Countdown
        size="large"
        showLabels
        show={['hours', 'minutes', 'seconds']}
        targets={[{ id: 'end', iso: round.endsAt, label: paused ? `${name} is paused` : `${name} ends in`, display: paused ? 'The clock is stopped' : `Ends at ${readable(round.endsAt)}` }]}
        builtAtIso={builtAtIso}
        units={units}
        endedText={`${name} is ending`}
        clockOffsetMs={offsetMs}
        frozenAtIso={paused ? builtAtIso : undefined}
      />
    </>
  );
}
