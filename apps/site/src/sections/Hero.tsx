import { useRef, type CSSProperties } from 'react';
import { Button, Countdown, ParticleText, useCursorMask } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import { themeAsset } from '../assetUrl.ts';
import './hero.css';

type SectionProps = { data: SiteData };

// Minimal on purpose, in the spirit of the Bashaway page: the logo, one short
// Team Registration button (opens the portal registration page) and the countdown below it. The logo image is the h1: its alt text is the
// event name.
export function Hero({ data }: SectionProps)
{
  const { effects, copy, assets } = data.theme;
  const heroRef = useRef<HTMLElement>(null);
  const showPortraits = effects.portraits && Boolean(assets.portraitLeft) && Boolean(assets.portraitRight);

  // The two edge portraits are revealed only where the cursor light falls on them.
  useCursorMask(heroRef, showPortraits);

  // Real milestones once the dates are confirmed; until then one placeholder target with no date shown.
  const { datesConfirmed, placeholderCountdownTo } = data.event;
  const countdownTargets = datesConfirmed || !placeholderCountdownTo
    ? data.timeline.map((entry) => ({
      id: entry.id,
      iso: entry.iso,
      label: entry.countdownLabel,
      display: `${entry.day} ${entry.month} ${entry.year}, ${entry.time}`,
    }))
    : [{
      id: 'placeholder',
      iso: placeholderCountdownTo,
      label: copy.countdown.tbdHero,
      display: copy.countdown.tbd,
    }];

  return (
    <section ref={heroRef} id="top" className="hero" aria-labelledby="hero-title" data-hero>
      {showPortraits && assets.portraitLeft && assets.portraitRight ? (
        <>
          <span
            className="hero__portrait hero__portrait--left"
            data-portrait
            aria-hidden="true"
            style={{ '--art': `url("${themeAsset(assets.portraitLeft)}")`, '--portrait-radius': `${effects.portraitRadius}px` } as CSSProperties}
          />
          <span
            className="hero__portrait hero__portrait--right"
            data-portrait
            aria-hidden="true"
            style={{ '--art': `url("${themeAsset(assets.portraitRight)}")`, '--portrait-radius': `${effects.portraitRadius}px` } as CSSProperties}
          />
        </>
      ) : null}

      <div className="container hero__inner">
        <div className="hero__top">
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
        </div>

        <Button href={data.event.urls.portalRegister} size="lg" magnetic={effects.magneticButtons} external>
          {copy.hero.registerCta}
        </Button>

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
