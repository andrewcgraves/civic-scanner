import type { ReactNode } from "react";

import { LinkArrow } from "./link-arrow";
import { LINK_KIND_CLASS, type LinkKind } from "./link-styles";

const EXTERNAL_LINK_NOTE = "(leaves Civic Scanner)";

export function isWebUrl(href: unknown): href is string {
  if (typeof href !== "string") {
    return false;
  }
  try {
    const { protocol } = new URL(href);
    return protocol === "https:" || protocol === "http:";
  } catch {
    return false;
  }
}

export function ExternalLink({
  href,
  kind = "sentence",
  children,
}: {
  href: string;
  kind?: LinkKind;
  children: ReactNode;
}) {
  if (!isWebUrl(href)) {
    return <span>{children}</span>;
  }
  return (
    <a
      href={href}
      rel="external noopener noreferrer"
      className={LINK_KIND_CLASS[kind]}
    >
      {children}
      <LinkArrow direction="out" />{" "}
      <span className="sr-only">{EXTERNAL_LINK_NOTE}</span>
    </a>
  );
}
