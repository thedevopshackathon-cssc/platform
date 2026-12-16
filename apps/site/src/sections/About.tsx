import { PhotoStrip, Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './about.css';

type SectionProps = { data: SiteData };

// About the organiser, with a gallery of past event photos. The gallery appears only
// when photos exist in config/assets/cssc-photos.
export function About({ data }: SectionProps)
{
  const { copy, effects } = data.theme;
  const { committee } = data.event.event;
  const paragraphs = (committee.about ?? '').split(/\n\s*\n/).map((text) => text.trim()).filter(Boolean);
  const photos = data.aboutPhotos.map((stem) => ({
    src: `${import.meta.env.BASE_URL}event/cssc-photos/${stem}.webp`,
    alt: copy.sections.about.photoAlt,
  }));

  if (paragraphs.length === 0 && photos.length === 0)
  {
    return null;
  }

  return (
    <section id="about" className="section about" aria-labelledby="about-title">
      <div className="container">
        <SectionHeading id="about-title" title={copy.sections.about.title} />

        <Reveal className="about__text" enabled={effects.scrollReveal}>
          {paragraphs.map((text) => (
            <p key={text}>{text}</p>
          ))}
        </Reveal>

        {photos.length > 0 ? (
          <Reveal className="about__photos" enabled={effects.scrollReveal} delay={100}>
            <PhotoStrip photos={photos} />
          </Reveal>
        ) : null}
      </div>
    </section>
  );
}
