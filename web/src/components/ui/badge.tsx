import {
  BADGE_CANCELLED_CLASS,
  BADGE_CLASS,
  BADGE_HELD_CLASS,
  BADGE_SCHEDULED_CLASS,
} from "@andrewcgraves/a-theme/recipes";
import type { ReactNode } from "react";

export type BadgeTone =
  "neutral" | "scheduled" | "held" | "cancelled" | "error" | "ai";

function tinted(colors: string): string {
  return BADGE_CLASS.replace("border-border text-ink", colors);
}

const TONES: Record<BadgeTone, string> = {
  neutral: BADGE_CLASS,
  scheduled: BADGE_SCHEDULED_CLASS,
  held: BADGE_HELD_CLASS,
  cancelled: BADGE_CANCELLED_CLASS,
  error: tinted("border-error-line bg-error-surface text-error-ink"),
  ai: tinted("border-ai-line bg-ai-surface text-ai-ink"),
};

export function Badge({
  tone = "neutral",
  children,
}: {
  tone?: BadgeTone;
  children: ReactNode;
}) {
  return <span className={`${TONES[tone]} shrink-0`}>{children}</span>;
}
