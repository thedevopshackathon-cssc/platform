import { Accordion, Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';

type SectionProps = { data: SiteData };

export function Faq({ data }: SectionProps)
{
  const { copy, effects } = data.theme;

  return (
    <section id="faq" className="section faq" aria-labelledby="faq-title">
      <div className="container">
        <SectionHeading id="faq-title" title={copy.sections.faq.title} />
        <Reveal enabled={effects.scrollReveal}>
          <Accordion items={data.event.faq} />
        </Reveal>
      </div>
    </section>
  );
}
