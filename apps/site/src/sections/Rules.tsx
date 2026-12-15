import { Check, X } from '@phosphor-icons/react/dist/ssr';
import { Button, Card, Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './rules.css';

type SectionProps = { data: SiteData };

// Rules in two parts: the plain list on the left, and the AI policy as its own panel.
export function Rules({ data }: SectionProps)
{
  const { copy, effects } = data.theme;
  const reveal = effects.scrollReveal;

  return (
    <section id="rules" className="section rules" aria-labelledby="rules-title">
      <div className="container">
        <SectionHeading id="rules-title" title={copy.sections.rules.title} intro={copy.sections.rules.intro} />

        <div className="rules__grid">
          <Reveal enabled={reveal}>
            <ul className="rules__list">
              {copy.rules.points.map((point) => (
                <li key={point} className="rules__item">
                  {point}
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

          <Reveal enabled={reveal} delay={140}>
            <Card as="article" glow={effects.glowCards} className="rules__ai">
              <h3 className="rules__ai-title">{copy.rules.aiTitle}</h3>
              <div className="rules__ai-columns">
                <div>
                  <h4 className="rules__ai-heading">{copy.rules.aiAllowedTitle}</h4>
                  <ul className="rules__ai-list">
                    {copy.rules.aiAllowed.map((text) => (
                      <li key={text}>
                        <Check size={20} weight="bold" className="rules__icon rules__icon--yes" aria-hidden="true" />
                        <span>{text}</span>
                      </li>
                    ))}
                  </ul>
                </div>
                <div>
                  <h4 className="rules__ai-heading">{copy.rules.aiBlockedTitle}</h4>
                  <ul className="rules__ai-list">
                    {copy.rules.aiBlocked.map((text) => (
                      <li key={text}>
                        <X size={20} weight="bold" className="rules__icon rules__icon--no" aria-hidden="true" />
                        <span>{text}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </div>
            </Card>
          </Reveal>
        </div>
      </div>
    </section>
  );
}
