import { useRef } from 'react';
import { Button, Reveal, SectionHeading, useActiveItem } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './rules.css';

type SectionProps = { data: SiteData };

// Every rule is a long card. The card under your cursor lights up (on touch screens, the
// card crossing the middle of the screen)
// and the others step back, so you always know which rule you are reading.
export function Rules({ data }: SectionProps)
{
  const { copy, effects } = data.theme;
  const listRef = useRef<HTMLUListElement>(null);

  useActiveItem(listRef, '.rules__rule');

  return (
    <section id="rules" className="section rules" aria-labelledby="rules-title">
      <div className="container">
        <SectionHeading id="rules-title" title={copy.sections.rules.title} intro={copy.sections.rules.intro} />

        <Reveal enabled={effects.scrollReveal}>
          <ul ref={listRef} className="rules__list">
            {copy.rules.list.map((rule) => (
              <li key={rule} className="rules__rule">
                <span className="rules__marker" aria-hidden="true" />
                <p className="rules__text">{rule}</p>
              </li>
            ))}
          </ul>

          {data.event.links.rules ? (
            <div className="rules__full">
              <Button href={data.event.links.rules} variant="ghost" external>
                {copy.rules.fullRules}
              </Button>
            </div>
          ) : null}
        </Reveal>
      </div>
    </section>
  );
}
