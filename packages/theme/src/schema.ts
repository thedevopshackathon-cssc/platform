import { z } from 'zod';

const hexColor = z.string().regex(/^#[0-9a-fA-F]{6}$/, 'must be a 6 digit hex colour like #0B0F17');
const text = z.string().min(1);
const textList = z.array(text).min(1);

// Every colour a front end may use. UI code reads these as CSS variables
// (for example `accent` becomes `--color-accent`), never as literal hex values.
const colorTokens = z.object({
  bg: hexColor,
  surface: hexColor,
  raised: hexColor,
  border: hexColor,
  text: hexColor,
  textSecondary: hexColor,
  textMuted: hexColor,
  accent: hexColor,
  accentText: hexColor,
  success: hexColor,
  warning: hexColor,
  error: hexColor,
  difficultyEasy: hexColor,
  difficultyMedium: hexColor,
  difficultyHard: hexColor,
  terminalBg: hexColor,
  terminalText: hexColor,
  terminalPrompt: hexColor,
  terminalError: hexColor,
  terminalPath: hexColor,
  rankGold: hexColor,
  rankSilver: hexColor,
  rankBronze: hexColor,
  // Track cards: Docker and Kubernetes get their own colours (Linux uses the accent).
  trackDocker: hexColor,
  trackKubernetes: hexColor,
  trackCicd: hexColor,
  trackNetworking: hexColor,
  trackIncident: hexColor,
  trackText: hexColor,
});

const fontFace = z.object({
  family: text,
  // Path relative to themes/<name>/assets/
  file: text,
  weight: text,
  stretch: text.optional(),
});

const milestone = z.object({
  title: text,
  blurb: text,
  countdownLabel: text,
});

export const themeSchema = z.object({
  name: text,
  label: text,
  tagline: text,
  description: text,
  mode: z.enum(['dark', 'light']),

  tokens: z.object({
    color: colorTokens,
    font: z.object({
      // Headings everywhere.
      display: text,
      // A wide, heavy face for the particle line and the ticker strip.
      wide: text,
      body: text,
      mono: text,
      // The terminal in the portal: a plain, narrow monospace face so 120 columns stay large enough to read.
      terminal: text,
    }),
    // Size of 1rem, as a percentage of the browser default. 80% makes the whole page 20% smaller.
    rootFontSize: text,
    radius: z.object({
      control: text,
      card: text,
      pill: text,
    }),
  }),

  // Self-hosted font files that ship inside the theme pack.
  fonts: z.array(fontFace),

  // Switches for the interactive effects. Every effect also respects the
  // visitor's "reduce motion" setting, whatever is chosen here.
  effects: z.object({
    splash: z.boolean(),
    // Hidden pattern revealed under the cursor across the whole page.
    reveal: z.boolean(),
    revealRadius: z.number().int().min(60).max(400),
    // Two drawings at the hero edges, shown only where the cursor falls.
    portraits: z.boolean(),
    portraitRadius: z.number().int().min(80).max(500),
    particles: z.boolean(),
    particleText: text,
    magneticButtons: z.boolean(),
    glowCards: z.boolean(),
    scrollReveal: z.boolean(),
  }),

  // Story words. Challenge authors and copy write {{vocab.city}} and so on.
  vocab: z.record(z.string(), text),

  assets: z.object({
    // Full logo (mark plus name) as one image, and its width divided by its height.
    logo: text,
    logoAspect: z.number().positive(),
    // The mark alone, for small spaces such as the loading screen.
    emblem: text,
    favicon: text,
    social: text,
    waiting: text,
    // Optional line-art portraits for the hero (white lines on transparent).
    portraitLeft: text.optional(),
    portraitRight: text.optional(),
    // Tile (SVG) of the hidden pattern. Only its shapes matter; the accent colour fills them.
    mesh: text,
  }),

  copy: z.object({
    brandLine: text,
    hero: z.object({
      edition: text,
      registerCta: text,
    }),
    ticker: textList,
    tickerLabel: text,
    nav: z.object({
      competition: text,
      timeline: text,
      rules: text,
      prizes: text,
      partners: text,
      portal: text,
      menu: text,
      skip: text,
    }),
    sections: z.object({
      competition: z.object({ title: text, intro: text }),
      tracks: z.object({ title: text, intro: text }),
      timeline: z.object({ title: text, intro: text }),
      rules: z.object({ title: text, intro: text }),
      prizes: z.object({ title: text, intro: text }),
      partners: z.object({ title: text, intro: text, openSlot: text, cta: text }),
      about: z.object({ title: text, photoAlt: text }),
      faq: z.object({ title: text }),
    }),
    // The competition trail: three stops, in order.
    journey: z.array(z.object({ label: text, title: text })).length(3),
    milestones: z.object({
      registrationOpens: milestone,
      registrationCloses: milestone,
      round1Start: milestone,
      resultsAnnounced: milestone,
      round2Start: milestone,
      awards: milestone,
    }),
    rules: z.object({
      // The rules as plain bullet points.
      list: textList,
      fullRules: text,
    }),
    // The privacy notice linked from the registration form: a short list of plain statements.
    privacy: z.object({ title: text, intro: text, list: textList }),
    // Names for navigation areas, read out by screen readers.
    a11y: z.object({ primaryNav: text, mobileNav: text, footerNav: text }),
    countdown: z.object({
      days: text,
      hours: text,
      minutes: text,
      ended: text,
      // Shown in place of a date or the countdown while the event dates are not confirmed.
      tbd: text,
      tbdHero: text,
      tbdTimelineIntro: text,
    }),
    footer: z.object({
      organiserAbout: text,
      eventAbout: text,
      connectTitle: text,
      instagramLabel: text,
      linkedinLabel: text,
    }),
    states: z.object({
      waitingAlt: text,
      notReleased: z.object({ title: text, body: text }),
      frozen: z.object({ title: text, body: text }),
    }),
    splash: z.object({
      status: text,
      loading: text,
      quote: text,
    }),
  }),
});

export type ThemePack = z.infer<typeof themeSchema>;
export type ColorTokenName = keyof ThemePack['tokens']['color'];
