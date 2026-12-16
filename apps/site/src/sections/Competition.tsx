import { FlagCheckered, Flask, Globe } from '@phosphor-icons/react/dist/ssr';
import type { Icon } from '@phosphor-icons/react';
import { Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './competition.css';

type SectionProps = { data: SiteData };

// One icon per stop on the trail, in order. The last stop is the finish.
const stopIcons: Icon[] = [Flask, Globe, FlagCheckered];

// Where each pin sits on the map strip, as percentages of its width and height.
// The curve in the SVG below passes through exactly these three points.
const pinPositions = [
  { left: 16.667, top: 31.25 },
  { left: 50, top: 73.75 },
  { left: 83.333, top: 31.25 },
];

// What the event is, then the journey: a footpath of three stops dropped on a map.
export function Competition({ data }: SectionProps)
{
  const { copy, effects } = data.theme;
  const lastIndex = copy.journey.length - 1;

  return (
    <section id="competition" className="section competition" aria-labelledby="competition-title">
      <div className="container">
        <SectionHeading id="competition-title" title={copy.sections.competition.title} />

        <p className="competition__lead">{copy.sections.competition.intro}</p>

        <Reveal className="journey" enabled={effects.scrollReveal}>
          {/* Wide screens: a winding dotted path with a pin at each stop. Decorative only. */}
          <div className="journey__map" aria-hidden="true">
            <svg className="journey__svg" viewBox="0 0 1216 160" fill="none">
              <defs>
                <mask id="journey-reveal" maskUnits="userSpaceOnUse" x="0" y="0" width="1216" height="160">
                  <path
                    className="journey__draw"
                    pathLength="1"
                    d="M0 104 C100 104 130 50 202.7 50 C330 50 460 118 608 118 C756 118 886 50 1013.3 50 C1086 50 1116 104 1216 104"
                    stroke="#fff"
                    strokeWidth="40"
                  />
                </mask>
              </defs>
              <path
                className="journey__trail"
                mask="url(#journey-reveal)"
                d="M0 104 C100 104 130 50 202.7 50 C330 50 460 118 608 118 C756 118 886 50 1013.3 50 C1086 50 1116 104 1216 104"
                strokeWidth="6"
                strokeLinecap="round"
                strokeDasharray="0.1 17"
              />
            </svg>
            {copy.journey.map((
              stop,
              idx,
            ) =>
            {
              const StopIcon = stopIcons[idx] ?? Flask;
              const position = pinPositions[idx] ?? pinPositions[0]!;

              return (
                <span
                  key={stop.title}
                  className={`journey__pin journey__pin--map${idx === lastIndex ? ' journey__pin--finish' : ''}`}
                  style={{ left: `${position.left}%`, top: `${position.top}%` }}
                >
                  <StopIcon size={26} weight="bold" />
                </span>
              );
            })}
          </div>

          <ol className="journey__stops">
            {copy.journey.map((
              stop,
              idx,
            ) =>
            {
              const StopIcon = stopIcons[idx] ?? Flask;

              return (
                <li key={stop.title} className="journey__stop">
                  {/* Narrow screens: the pin sits beside its card on a vertical trail. */}
                  <span
                    className={`journey__pin journey__pin--inline${idx === lastIndex ? ' journey__pin--finish' : ''}`}
                    aria-hidden="true"
                  >
                    <StopIcon size={26} weight="bold" />
                  </span>
                  <div className="journey__card">
                    <span className="journey__number" aria-hidden="true">
                      {String(idx + 1).padStart(2, '0')}
                    </span>
                    <p className="journey__label">{stop.label}</p>
                    <h3 className="journey__title">{stop.title}</h3>
                  </div>
                </li>
              );
            })}
          </ol>
        </Reveal>
      </div>
    </section>
  );
}
