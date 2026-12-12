import {
  BADGE_CANCELLED_CLASS,
  BADGE_CLASS,
  BADGE_HELD_CLASS,
  BADGE_SCHEDULED_CLASS,
} from "@andrewcgraves/a-theme/recipes";
import type { ReactNode } from "react";

export type BadgeTone =
  "neutral" | "scheduled" | "held" | "cancelled" | "error";

const ERROR_BADGE_CLASS = BADGE_CLASS.replace(
  "border-border text-ink",
  "border-error/30 bg-error/8 text-error",
);

const TONES: Record<BadgeTone, string> = {
  neutral: BADGE_CLASS,
  scheduled: BADGE_SCHEDULED_CLASS,
  held: BADGE_HELD_CLASS,
  cancelled: BADGE_CANCELLED_CLASS,
  error: ERROR_BADGE_CLASS,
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
