const COLOR_TRANSITION = "transition-colors duration-200 ease-(--ease-smooth)";

export const PROSE_LINK_CLASS = `text-ink underline decoration-ink-faint decoration-1 underline-offset-3 ${COLOR_TRANSITION} hover:decoration-ink`;

export const QUIET_LINK_CLASS = `text-ink-muted ${COLOR_TRANSITION} hover:text-ink`;

export const STANDALONE_LINK_CLASS = `font-medium ${QUIET_LINK_CLASS}`;

export const TITLE_LINK_HOVER_CLASS =
  "decoration-ink decoration-1 underline-offset-3";

export const TITLE_LINK_CLASS = `text-ink ${TITLE_LINK_HOVER_CLASS} hover:underline`;

export const LINK_KIND_CLASS = {
  prose: PROSE_LINK_CLASS,
  standalone: STANDALONE_LINK_CLASS,
  title: TITLE_LINK_CLASS,
} as const;

export type LinkKind = keyof typeof LINK_KIND_CLASS;
