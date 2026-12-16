import { Button, Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './partners.css';

type SectionProps = { data: SiteData };

// Logo wall by tier. Logos only, no captions. A tier with no partners yet shows an open slot.
export function Partners({ data }: SectionProps)
{
  const { copy, effects } = data.theme;

  return (
    <section id="partners" className="section partners" aria-labelledby="partners-title">
      <div className="container">
        <SectionHeading
          id="partners-title"
          title={copy.sections.partners.title}
          intro={copy.sections.partners.intro}
        />

        <div className="partners__tiers">
          {data.event.partners.map((
            tier,
            idx,
          ) => (
            <Reveal key={tier.tier} className="partners__tier" delay={idx * 80} enabled={effects.scrollReveal}>
              <h3 className="partners__tier-label">{tier.label}</h3>
              <ul className="partners__slots">
                {tier.partners.length === 0 ? (
                  <li className="partners__slot partners__slot--open">{copy.sections.partners.openSlot}</li>
                ) : (
                  tier.partners.map((partner) => (
                    <li key={partner.name} className="partners__slot">
                      {partner.logo ? (
                        <img
                          src={`${import.meta.env.BASE_URL}event/${partner.logo}`}
                          alt={partner.name}
                          loading="lazy"
                        />
                      ) : (
                        <span className="partners__name">{partner.name}</span>
                      )}
                    </li>
                  ))
                )}
              </ul>
            </Reveal>
          ))}
        </div>

        <div className="partners__cta">
          <Button href={`mailto:${data.event.event.committee.email}`} variant="ghost">
            {copy.sections.partners.cta}
          </Button>
        </div>
      </div>
    </section>
  );
}
