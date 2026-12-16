import type { EventConfig } from '@hackathon/config';
import { interpolateDeep } from './interpolate.ts';
import type { ThemePack } from './schema.ts';

export type TimelineEntry = {
  id: string;
  iso: string;
  day: string;
  month: string;
  year: string;
  time: string;
  title: string;
  blurb: string;
  countdownLabel: string;
};

// Everything the public site needs, fully resolved: placeholders replaced,
// dates formatted. The site renders this and nothing else, so no event text
// can hide inside a component.
export type SiteData = {
  event: EventConfig;
  theme: Pick<ThemePack, 'name' | 'label' | 'tagline' | 'description' | 'mode' | 'effects' | 'assets' | 'copy' | 'vocab'>;
  timeline: TimelineEntry[];
  pageTitle: string;
  // File names (without extension) of the photos in config/assets/cssc-photos, in order.
  aboutPhotos: string[];
  // Fixed at build time so the server HTML and the first browser render agree.
  builtAtIso: string;
};

// The order milestones appear on the timeline. Each key exists in both
// event.dates and theme.copy.milestones.
const milestoneOrder = [
  'registrationOpens',
  'registrationCloses',
  'round1Start',
  'resultsAnnounced',
  'round2Start',
  'awards',
] as const;

function formatPart(
  date: Date,
  timeZone: string,
  options: Intl.DateTimeFormatOptions,
): string
{
  return new Intl.DateTimeFormat('en-GB', { timeZone, ...options }).format(date);
}

export function buildSiteData(
  rawEvent: EventConfig,
  rawTheme: ThemePack,
  builtAt: Date,
): SiteData
{
  // Step 1: replace {{vocab.x}} and {{event.x}} placeholders everywhere.
  const context = { vocab: rawTheme.vocab, event: rawEvent };
  const event = interpolateDeep(rawEvent, context);
  const copy = interpolateDeep(rawTheme.copy, context);

  // Step 2: format each milestone date in the event's own timezone.
  const { timezone, timezoneLabel } = event.locale;

  const timeline: TimelineEntry[] = milestoneOrder.map((milestoneId) =>
  {
    const iso = event.dates[milestoneId];
    const date = new Date(iso);
    const milestone = copy.milestones[milestoneId];

    return {
      id: milestoneId,
      iso,
      day: formatPart(date, timezone, { day: 'numeric' }),
      month: formatPart(date, timezone, { month: 'short' }),
      year: formatPart(date, timezone, { year: 'numeric' }),
      time: `${formatPart(date, timezone, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })} ${timezoneLabel}`,
      title: milestone.title,
      blurb: milestone.blurb,
      countdownLabel: milestone.countdownLabel,
    };
  });

  // Step 3: assemble the page title and the final object.
  return {
    event,
    theme: {
      name: rawTheme.name,
      label: rawTheme.label,
      tagline: rawTheme.tagline,
      description: rawTheme.description,
      mode: rawTheme.mode,
      effects: rawTheme.effects,
      assets: rawTheme.assets,
      copy,
      vocab: rawTheme.vocab,
    },
    timeline,
    aboutPhotos: [],
    pageTitle: `${event.event.name} ${event.event.year} | ${rawTheme.label}`,
    // Rounded down to the start of the UTC day so the server render and the browser
    // bundle (built in two separate steps) always carry the same value.
    builtAtIso: `${builtAt.toISOString().slice(0, 10)}T00:00:00.000Z`,
  };
}
