import { useNow } from '../effects/useNow.ts';
import './countdown.css';

export type CountdownTarget = {
  id: string;
  iso: string;
  // Text such as "Registration closes in".
  label: string;
  // The same moment as readable text, such as "20 Feb 2027, 23:59 IST".
  display: string;
};

type UnitName = 'days' | 'hours' | 'minutes' | 'seconds';

type CountdownProps = {
  targets: CountdownTarget[];
  builtAtIso: string;
  units: { days: string; hours: string; minutes: string; seconds?: string };
  endedText: string;
  // When false the label and date are kept for screen readers only.
  showLabels?: boolean;
  // Which tiles to show, in order. The default is days, hours and minutes, as on the public site.
  show?: UnitName[];
  // Milliseconds to add to this computer's clock, so a screen follows the server's time instead of its own.
  clockOffsetMs?: number;
  // Hold the count at this moment instead of letting it run, for a paused round.
  frozenAtIso?: string;
  // "large" is for a projector or a TV.
  size?: 'normal' | 'large';
};

function pad(value: number): string
{
  return String(value).padStart(2, '0');
}

// Counts down to the next milestone. The label and the date are real text, so the page is complete without
// JavaScript. The numbers appear after the page loads, and are hidden from screen readers so they do not
// announce every tick. One component serves the public site, the venue screen and anything else that needs a clock.
export function Countdown({
  targets,
  builtAtIso,
  units,
  endedText,
  showLabels = true,
  show = ['days', 'hours', 'minutes'],
  clockOffsetMs = 0,
  frozenAtIso,
  size = 'normal',
}: CountdownProps)
{
  const now = useNow();
  const reference = frozenAtIso ? Date.parse(frozenAtIso) : (now ?? Date.parse(builtAtIso)) + clockOffsetMs;
  const next = targets.find((target) => Date.parse(target.iso) > reference);

  if (!next)
  {
    return <p className="countdown__ended">{endedText}</p>;
  }

  // Until the browser has the real time, show zeros. The numbers are hidden then, and
  // this keeps the server HTML and the first browser render identical.
  const ready = now !== null || Boolean(frozenAtIso);
  const remainingSeconds = ready ? Math.max(0, Math.floor((Date.parse(next.iso) - reference) / 1000)) : 0;
  const values: Record<UnitName, number> = {
    days: Math.floor(remainingSeconds / 86400),
    hours: show.includes('days') ? Math.floor((remainingSeconds % 86400) / 3600) : Math.floor(remainingSeconds / 3600),
    minutes: Math.floor((remainingSeconds % 3600) / 60),
    seconds: remainingSeconds % 60,
  };
  const parts = show.map((key) => ({ key, value: values[key], label: units[key] ?? '' }));

  return (
    <div className={size === 'large' ? 'countdown countdown--large' : 'countdown'}>
      <p className={showLabels ? 'countdown__label' : 'sr-only'}>{next.label}</p>
      <p className={showLabels ? 'countdown__date' : 'sr-only'}>
        <time dateTime={next.iso}>{next.display}</time>
      </p>
      <ul className="countdown__units" data-ready={ready} aria-hidden="true">
        {parts.map((part) => (
          <li key={part.key} className="countdown__unit">
            <span className="countdown__number">{pad(part.value)}</span>
            <span className="countdown__unit-label">{part.label}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
