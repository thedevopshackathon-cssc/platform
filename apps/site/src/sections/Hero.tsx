import { Countdown, ParticleText } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import { themeAsset } from '../assetUrl.ts';
import './hero.css';

type SectionProps = { data: SiteData };

// Minimal on purpose, in the spirit of the Bashaway page: the logo, one short
// line and the countdown. Go to Portal lives in the header. The logo image is the h1: its alt text is the
// event name.
export function Hero({ data }: SectionProps)
{
  const { effects, copy, assets } = data.theme;
  const countdownTargets = data.timeline.map((entry) => ({
    id: entry.id,
    iso: entry.iso,
    label: entry.countdownLabel,
    display: `${entry.day} ${entry.month} ${entry.year}, ${entry.time}`,
  }));

  return (
    <section id="top" className="hero" aria-labelledby="hero-title" data-hero>
      <div className="container hero__inner">
        <h1 id="hero-title" className="hero__logo">
          <img
            src={themeAsset(assets.logo)}
            alt={data.event.event.name}
            className="hero__logo-image"
            style={{ aspectRatio: assets.logoAspect }}
            height="120"
          />
        </h1>

        {effects.particles ? (
          <ParticleText text={effects.particleText} enabled hostSelector="[data-hero]" />
        ) : (
          <p className="hero__edition">{copy.hero.edition}</p>
        )}

        <p className="hero__lead">{copy.hero.lead}</p>

        <div className="hero__countdown">
          <Countdown
            targets={countdownTargets}
            builtAtIso={data.builtAtIso}
            units={copy.countdown}
            endedText={copy.countdown.ended}
            showLabels={false}
          />
        </div>

      </div>
    </section>
  );
}
