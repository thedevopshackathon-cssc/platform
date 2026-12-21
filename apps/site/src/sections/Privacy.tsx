import { Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './rules.css';

type SectionProps = { data: SiteData };

// The privacy notice the registration form links to. It reuses the rules list styling: one plain statement per row.
export function Privacy({ data }: SectionProps)
{
  const { copy, effects } = data.theme;

  return (
    <section id="privacy" className="section rules" aria-labelledby="privacy-title">
      <div className="container">
        <SectionHeading id="privacy-title" title={copy.privacy.title} intro={copy.privacy.intro} />

        <Reveal enabled={effects.scrollReveal}>
          <ul className="rules__list">
            {copy.privacy.list.map((statement) => (
              <li key={statement} className="rules__rule rules__rule--static">
                <span className="rules__marker" aria-hidden="true" />
                <p className="rules__text">{statement}</p>
              </li>
            ))}
          </ul>
        </Reveal>
      </div>
    </section>
  );
}
