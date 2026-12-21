import { Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './timeline.css';

type SectionProps = { data: SiteData };

// Milestones as a row of cards. On wide screens the card under the cursor (or with
// keyboard focus) widens to show its description. On narrow screens they stack and
// every description is visible.
export function Timeline({ data }: SectionProps)
{
  const { copy, effects } = data.theme;
  const { datesConfirmed } = data.event;

  return (
    <section id="timeline" className="section timeline" aria-labelledby="timeline-title">
      <div className="container">
        <SectionHeading
          id="timeline-title"
          title={copy.sections.timeline.title}
          intro={datesConfirmed ? copy.sections.timeline.intro : copy.countdown.tbdTimelineIntro}
        />

        <Reveal enabled={effects.scrollReveal}>
          <ol className="timeline__list">
            {data.timeline.map((entry) => (
              // Focusable so keyboard users can open the card; the text is also in the page flow for screen readers.
              // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
              <li key={entry.id} className="timeline__card" tabIndex={0}>
                {datesConfirmed ? (
                  <time className="timeline__date" dateTime={entry.iso}>
                    <span className="timeline__day">{entry.day}</span>
                    <span className="timeline__month">{entry.month}</span>
                    <span className="timeline__year">{entry.year}</span>
                  </time>
                ) : (
                  <p className="timeline__date timeline__date--tbd">
                    <span className="timeline__tbd">{copy.countdown.tbd}</span>
                  </p>
                )}
                <div className="timeline__text">
                  <h3 className="timeline__title">{entry.title}</h3>
                  <p className="timeline__blurb">{entry.blurb}</p>
                </div>
                {datesConfirmed ? <p className="timeline__time">{entry.time}</p> : null}
              </li>
            ))}
          </ol>
        </Reveal>
      </div>
    </section>
  );
}
