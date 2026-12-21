import { useRef } from 'react';
import { Marquee, NavBar, RevealMesh, useGlow, useRevealOnScroll } from '@hackathon/ui';
import '@hackathon/ui/base.css';
import type { SiteData } from '@hackathon/theme';
import { themeAsset } from './assetUrl.ts';
import { About } from './sections/About.tsx';
import { Competition } from './sections/Competition.tsx';
import { Faq } from './sections/Faq.tsx';
import { Footer } from './sections/Footer.tsx';
import { Hero } from './sections/Hero.tsx';
import { Partners } from './sections/Partners.tsx';
import { Privacy } from './sections/Privacy.tsx';
import { Prizes } from './sections/Prizes.tsx';
import { Rules } from './sections/Rules.tsx';
import { Splash } from './sections/Splash.tsx';
import { Timeline } from './sections/Timeline.tsx';
import { Tracks } from './sections/Tracks.tsx';
import './styles/site.css';

type AppProps = {
  data: SiteData;
};

// The whole public page. It reads only from `data`, which is built from
// config/event.yaml and the active theme pack.
export function App({ data }: AppProps)
{
  const { effects, copy, assets } = data.theme;
  const { committee } = data.event.event;
  const pageRef = useRef<HTMLDivElement>(null);

  // Page-wide effects, each switchable in the theme pack.
  useGlow(pageRef, effects.glowCards);
  useRevealOnScroll(effects.scrollReveal);

  const navLinks = [
    { href: '#competition', label: copy.nav.competition },
    { href: '#timeline', label: copy.nav.timeline },
    { href: '#rules', label: copy.nav.rules },
    { href: '#prizes', label: copy.nav.prizes },
    { href: '#partners', label: copy.nav.partners },
  ];

  return (
    <div ref={pageRef} className="page">
      <a href="#main" className="skip-link">
        {copy.nav.skip}
      </a>

      {effects.reveal ? <RevealMesh src={themeAsset(assets.mesh)} radius={effects.revealRadius} /> : null}

      <Splash copy={copy.splash} emblemSrc={themeAsset(assets.emblem)} enabled={effects.splash} />

      <NavBar
        brandName={copy.brandLine}
        logoSrc={themeAsset(assets.logo)}
        logoAspect={assets.logoAspect}
        partner={
          committee.logo
            ? {
                name: committee.name,
                logoSrc: `${import.meta.env.BASE_URL}event/${committee.logo}`,
                logoAspect: committee.logoAspect ?? 2.2,
              }
            : undefined
        }
        homeHref="#top"
        links={navLinks}
        cta={{ href: data.event.urls.portal, label: copy.nav.portal }}
        menuLabel={copy.nav.menu}
        primaryNavLabel={copy.a11y.primaryNav}
        mobileNavLabel={copy.a11y.mobileNav}
        magneticCta={effects.magneticButtons}
      />

      <main id="main">
        <Hero data={data} />
        <Marquee items={copy.ticker} label={copy.tickerLabel} />
        <Competition data={data} />
        <Tracks data={data} />
        <Timeline data={data} />
        <Rules data={data} />
        <Prizes data={data} />
        <Partners data={data} />
        <About data={data} />
        <Faq data={data} />
        <Privacy data={data} />
      </main>

      <Footer data={data} />
    </div>
  );
}
