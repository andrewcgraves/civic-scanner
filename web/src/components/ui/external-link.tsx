import type { ReactNode } from "react";

import { LinkArrow } from "./link-arrow";
import { LINK_CLASS } from "./link-styles";

export const EXTERNAL_LINK_NOTE = "(leaves Civic Scanner)";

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
  children,
}: {
  href: string;
  children: ReactNode;
}) {
  if (!isWebUrl(href)) {
    return <span>{children}</span>;
  }
  return (
    <a href={href} rel="external noopener noreferrer" className={LINK_CLASS}>
      {children}
      <LinkArrow direction="out" />{" "}
      <span className="sr-only">{EXTERNAL_LINK_NOTE}</span>
    </a>
  );
}
