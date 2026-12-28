export const SITE_FLAG_KEYS = [
  "accounts",
  "agency-pages",
  "agency-rss-feeds",
  "agency-submissions",
  "billing",
  "meeting-pages",
] as const;

export const USER_FLAG_KEYS = [
  "meeting-audio",
  "meeting-transcripts",
  "webhook-directed-prompts",
  "webhook-subscriptions",
] as const;

export type SiteFlagKey = (typeof SITE_FLAG_KEYS)[number];

export type UserFlagKey = (typeof USER_FLAG_KEYS)[number];

export type FlagKey = SiteFlagKey | UserFlagKey;
