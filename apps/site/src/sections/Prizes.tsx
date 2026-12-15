import { Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './prizes.css';

type SectionProps = { data: SiteData };

const rankColors: Record<number, string> = {
  1: 'var(--color-rank-gold)',
  2: 'var(--color-rank-silver)',
  3: 'var(--color-rank-bronze)',
};

// A podium: first place stands tallest in the middle on wide screens, and
// leads the list on narrow ones.
export function Prizes({ data }: SectionProps)
{
  const { copy, effects } = data.theme;
  const prizes = [...data.event.prizes].sort((
first,
second
) => first.place - second.place);

  return (
    <section id="prizes" className="section prizes" aria-labelledby="prizes-title">
      <div className="container">
        <SectionHeading id="prizes-title" title={copy.sections.prizes.title} intro={copy.sections.prizes.intro} />

        <ol className="prizes__podium">
          {prizes.map((
            prize,
            idx,
          ) => (
            <Reveal
              as="li"
              key={prize.place}
              className={`prizes__step prizes__step--${prize.place}`}
              delay={idx * 110}
              enabled={effects.scrollReveal}
            >
              <div className="prizes__card" style={{ borderTopColor: rankColors[prize.place] ?? 'var(--color-border)' }}>
                <p className="prizes__place" style={{ color: rankColors[prize.place] ?? 'var(--color-text)' }}>
                  {prize.place}
                </p>
                <h3 className="prizes__title">{prize.title}</h3>
                <p className="prizes__reward">{prize.reward}</p>
              </div>
            </Reveal>
          ))}
        </ol>
      </div>
    </section>
  );
}
