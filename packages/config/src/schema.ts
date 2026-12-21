import { z } from 'zod';

// An ISO 8601 timestamp with an explicit offset, for example 2027-02-10T23:59:00+05:30.
const isoTimestamp = z
  .string()
  .refine(
    (value) => /[+-]\d{2}:\d{2}$|Z$/.test(value) && !Number.isNaN(Date.parse(value)),
    { message: 'must be an ISO 8601 timestamp with an offset, e.g. 2027-02-10T23:59:00+05:30' },
  );

// A URL, or an empty string meaning "not set yet". Empty links are hidden in the UI.
const optionalUrl = z.union([z.literal(''), z.url()]);

export const eventSchema = z.object({
  event: z.object({
    name: z.string().min(1),
    shortName: z.string().min(1),
    edition: z.number().int().positive(),
    year: z.number().int(),
    committee: z.object({
      name: z.string().min(1),
      email: z.string().min(1),
      // Logo file inside config/assets/, and its width divided by its height.
      // A few paragraphs about the organiser, separated by a blank line.
      about: z.string().optional(),
      logo: z.string().optional(),
      logoAspect: z.number().positive().optional(),
    }),
  }),

  // Folder name under themes/ that skins the whole event.
  theme: z.string().min(1),

  locale: z.object({
    timezone: z.string().min(1),
    timezoneLabel: z.string().min(1),
  }),

  urls: z.object({
    site: z.url(),
    portal: z.url(),
    // The page inside the portal where a team leader registers.
    portalRegister: z.url(),
    leaderboard: z.url(),
    admin: z.url(),
    api: z.url(),
  }),

  links: z.object({
    rules: optionalUrl,
    community: optionalUrl,
    repository: optionalUrl,
    instagram: optionalUrl,
    linkedin: optionalUrl,
  }),

  // While false, the public site shows "To be decided" instead of every date.
  datesConfirmed: z.boolean().default(false),
  // While the dates are not confirmed, the home page countdown runs to this moment instead.
  placeholderCountdownTo: isoTimestamp.optional(),

  dates: z.object({
    registrationOpens: isoTimestamp,
    registrationCloses: isoTimestamp,
    round1Start: isoTimestamp,
    round1End: isoTimestamp,
    resultsAnnounced: isoTimestamp,
    round2Start: isoTimestamp,
    round2End: isoTimestamp,
    awards: isoTimestamp,
  }),

  rounds: z.object({
    round1: z.object({
      capacityParticipants: z.number().int().positive(),
      durationHours: z.number().positive(),
      // Challenges are grouped into waves of waveSize. Only a grouping: admins release them by hand.
      waveSize: z.number().int().positive(),
      // A hint shown in the admin app (about how long between waves). It never releases anything.
      plannedIntervalMinutes: z.number().int().positive().optional(),
      challengeCount: z.number().int().positive(),
      // Challenges per track, for example { linux: 14, docker: 5 }.
      trackMix: z.record(z.string(), z.number().int().min(0)),
    }),
    round2: z.object({
      finalistTeams: z.number().int().positive(),
      challengeCount: z.number().int().positive(),
      trackMix: z.record(z.string(), z.number().int().min(0)),
      capacityParticipants: z.number().int().positive(),
      unlockThresholdPercent: z.number().int().min(1).max(100),
    }),
  }),

  teams: z.object({
    minSize: z.number().int().min(1).max(10),
    maxSize: z.number().int().min(1).max(10),
    maxTeams: z.number().int().min(1),
  }),

  privacy: z.object({
    retentionDays: z.number().int().positive(),
  }),

  scoring: z.object({
    firstSolverBonusPercent: z.number().min(0).max(100),
    bonusDecayMinutes: z.number().int().positive(),
    hintCostPercent: z.number().min(0).max(100),
    leaderboardFreezeMinutes: z.number().int().min(0),
  }),

  tracks: z
    .array(z.object({
        id: z.string().min(1),
        name: z.string().min(1),
        blurb: z.string().min(1),
        points: z.string().min(1),
      }),)
    .min(1),

  prizes: z
    .array(z.object({
        place: z.number().int().positive(),
        title: z.string().min(1),
        reward: z.string().min(1),
      }),)
    .min(1),

  partners: z.array(z.object({
      tier: z.string().min(1),
      label: z.string().min(1),
      partners: z.array(z.object({
          name: z.string().min(1),
          logo: z.string().optional(),
          url: optionalUrl.optional(),
        }),),
    }),),

  faq: z
    .array(z.object({
        question: z.string().min(1),
        answer: z.string().min(1),
      }),)
    .min(1),
});

export type EventConfig = z.infer<typeof eventSchema>;
