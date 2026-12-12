import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import type { ReactNode } from "react";

import { EXTERNAL_LINK_NOTE } from "./external-link";
import { LinkArrow } from "./link-arrow";

export function ExternalLinkCard({
  href,
  label,
  title,
  meta,
}: {
  href: string;
  label: string;
  title: ReactNode;
  meta?: ReactNode;
}) {
  return (
    <a
      href={href}
      rel="external noopener noreferrer"
      className={`group relative block ${CARD_CLASS} px-5 py-4 pr-12 transition-colors duration-200 ease-(--ease-smooth) hover:border-ink-faint`}
    >
      <span className="block t-label text-ink-muted">{label}</span>
      <span className="mt-1 block t-title text-ink">{title}</span>
      {meta === undefined ? null : (
        <span className="mt-1 block t-small text-ink-muted">{meta}</span>
      )}
      <span className="absolute top-4 right-5 text-ink-muted transition-colors duration-200 ease-(--ease-smooth) group-hover:text-ink">
        <LinkArrow direction="out" />
      </span>{" "}
      <span className="sr-only">{EXTERNAL_LINK_NOTE}</span>
    </a>
  );
}
