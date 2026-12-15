import { Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './competition.css';

type SectionProps = { data: SiteData };

// What the event is, and its two rounds, in plain words.
export function Competition({ data }: SectionProps)
{
  const { copy, effects } = data.theme;

  return (
    <section id="competition" className="section competition" aria-labelledby="competition-title">
      <div className="container">
        <SectionHeading
          id="competition-title"
          title={copy.sections.competition.title}
          intro={copy.sections.competition.intro}
        />

        <ol className="competition__rounds">
          {copy.rounds.map((
            round,
            idx,
          ) => (
            <Reveal as="li" key={round.label} className="competition__round" delay={idx * 120} enabled={effects.scrollReveal}>
              <p className="competition__round-label">{round.label}</p>
              <h3 className="competition__round-title">{round.title}</h3>
              <p className="competition__round-body">{round.body}</p>
            </Reveal>
          ))}
        </ol>
      </div>
    </section>
  );
}
