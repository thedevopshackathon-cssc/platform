import { Graph, Package, TerminalWindow } from '@phosphor-icons/react/dist/ssr';
import type { Icon } from '@phosphor-icons/react';
import { Card, Reveal, SectionHeading } from '@hackathon/ui';
import type { SiteData } from '@hackathon/theme';
import './tracks.css';

type SectionProps = { data: SiteData };

// Icons per track id. A track with no icon here simply shows none.
const trackIcons: Record<string, Icon> = {
  linux: TerminalWindow,
  docker: Package,
  kubernetes: Graph,
};

// Three tracks as an asymmetric bento: one tall lead tile and two stacked tiles.
export function Tracks({ data }: SectionProps)
{
  const { copy, effects } = data.theme;

  return (
    <section id="tracks" className="section tracks" aria-labelledby="tracks-title">
      <div className="container">
        <SectionHeading id="tracks-title" title={copy.sections.tracks.title} intro={copy.sections.tracks.intro} />

        <div className="tracks__grid">
          {data.event.tracks.map((
            track,
            idx,
          ) =>
          {
            const TrackIcon = trackIcons[track.id];

            return (
              <Reveal key={track.id} as="div" className={`tracks__cell tracks__cell--${idx}`} delay={idx * 100} enabled={effects.scrollReveal}>
                <Card as="article" glow={effects.glowCards} className="tracks__card">
                  <div className="tracks__top">
                    {TrackIcon ? <TrackIcon size={34} weight="bold" aria-hidden="true" /> : null}
                    <p className="tracks__count">
                      <span className="tracks__count-number">{track.challengesRound1}</span>
                      <span className="tracks__count-label">challenges in Round 1</span>
                    </p>
                  </div>
                  <div className="tracks__body">
                    <h3 className="tracks__name">{track.name}</h3>
                    <p className="tracks__blurb">{track.blurb}</p>
                    <p className="tracks__points">{track.points}</p>
                  </div>
                </Card>
              </Reveal>
            );
          })}
        </div>
      </div>
    </section>
  );
}
