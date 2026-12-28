export const FLAG_KEYS = [
  "accounts",
  "agency-pages",
  "agency-rss-feeds",
  "agency-submissions",
  "billing",
  "meeting-audio",
  "meeting-pages",
  "meeting-transcripts",
  "webhook-directed-prompts",
  "webhook-subscriptions",
] as const;

export type FlagKey = (typeof FLAG_KEYS)[number];
