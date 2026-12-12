import { INLINE_LINK_CLASS } from "@andrewcgraves/a-theme/recipes";
import type { ReactNode } from "react";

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
  children,
}: {
  href: string;
  children: ReactNode;
}) {
  if (!isWebUrl(href)) {
    return <span>{children}</span>;
  }
  return (
    <a
      href={href}
      rel="external noopener noreferrer"
      className={INLINE_LINK_CLASS}
    >
      {children} <span aria-hidden="true">{"↗"}</span>
      <span className="sr-only">{EXTERNAL_LINK_NOTE}</span>
    </a>
  );
}
