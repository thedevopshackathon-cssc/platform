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

type CountdownProps = {
  targets: CountdownTarget[];
  builtAtIso: string;
  units: { days: string; hours: string; minutes: string };
  endedText: string;
  // When false the label and date are kept for screen readers only.
  showLabels?: boolean;
};

function pad(value: number): string
{
  return String(value).padStart(2, '0');
}

// Counts down to the next milestone in days, hours and minutes. The label and the date
// are real text, so the page is complete without JavaScript. The numbers appear after
// the page loads, and are hidden from screen readers so they do not announce every tick.
export function Countdown({ targets, builtAtIso, units, endedText, showLabels = true }: CountdownProps)
{
  const now = useNow();
  const reference = now ?? Date.parse(builtAtIso);
  const next = targets.find((target) => Date.parse(target.iso) > reference);

  if (!next)
  {
    return <p className="countdown__ended">{endedText}</p>;
  }

  // Until the browser has the real time, show zeros. The numbers are hidden then, and
  // this keeps the server HTML and the first browser render identical.
  const remainingMinutes = now === null ? 0 : Math.max(0, Math.floor((Date.parse(next.iso) - now) / 60000));
  const parts = [
    { key: 'days', value: Math.floor(remainingMinutes / 1440), label: units.days },
    { key: 'hours', value: Math.floor((remainingMinutes % 1440) / 60), label: units.hours },
    { key: 'minutes', value: remainingMinutes % 60, label: units.minutes },
  ];

  return (
    <div className="countdown">
      <p className={showLabels ? 'countdown__label' : 'sr-only'}>{next.label}</p>
      <p className={showLabels ? 'countdown__date' : 'sr-only'}>
        <time dateTime={next.iso}>{next.display}</time>
      </p>
      <ul className="countdown__units" data-ready={now !== null} aria-hidden="true">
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
