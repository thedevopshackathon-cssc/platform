import { Graph, Globe, GitMerge, Package, Siren, TerminalWindow } from '@phosphor-icons/react/dist/ssr';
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
  cicd: GitMerge,
  networking: Globe,
  incident: Siren,
};

// Every track is one box of the same size, each in its own colour.
export function Tracks({ data }: SectionProps)
{
  const { copy, effects } = data.theme;

  return (
    <section id="tracks" className="section tracks" aria-labelledby="tracks-title">
      <div className="container">
        <SectionHeading id="tracks-title" title={copy.sections.tracks.title} intro={copy.sections.tracks.intro} />

        <ul className="tracks__grid">
          {data.event.tracks.map((
            track,
            idx,
          ) =>
          {
            const TrackIcon = trackIcons[track.id];

            return (
              <Reveal key={track.id} as="li" className="tracks__cell" delay={(idx % 3) * 100} enabled={effects.scrollReveal}>
                <Card as="article" glow={effects.glowCards} className="tracks__card" data-track={track.id}>
                  {TrackIcon ? <TrackIcon size={44} weight="bold" aria-hidden="true" /> : null}
                  <div className="tracks__body">
                    <h3 className="tracks__name">{track.name}</h3>
                    <p className="tracks__blurb">{track.blurb}</p>
                    <p className="tracks__points">{track.points}</p>
                  </div>
                </Card>
              </Reveal>
            );
          })}
        </ul>
      </div>
    </section>
  );
}
