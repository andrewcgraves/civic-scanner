const COLOR_TRANSITION = "transition-colors duration-200 ease-(--ease-smooth)";

const HOVER_UNDERLINE = "decoration-ink decoration-1 underline-offset-3";

export const TITLE_HOVER_UNDERLINE_CLASS = `${HOVER_UNDERLINE} group-hover:underline`;

export const QUIET_LINK_CLASS = `text-ink-muted ${COLOR_TRANSITION} hover:text-ink`;

export const STANDALONE_LINK_CLASS = `font-medium ${QUIET_LINK_CLASS}`;

export const SENTENCE_LINK_CLASS = `font-medium text-ink ${HOVER_UNDERLINE} hover:underline`;

export const LINK_KIND_CLASS = {
  sentence: SENTENCE_LINK_CLASS,
  standalone: STANDALONE_LINK_CLASS,
  title: `text-ink ${HOVER_UNDERLINE} hover:underline`,
} as const;

export type LinkKind = keyof typeof LINK_KIND_CLASS;
