import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";
import type { ReactNode } from "react";

import { LinkArrow } from "./link-arrow";

const ROW = "block px-4 py-4 sm:px-5";

export function LinkList({
  label,
  children,
}: {
  label?: string;
  children: ReactNode;
}) {
  return (
    <ul
      aria-label={label}
      className={`${CARD_CLASS} divide-y divide-border overflow-hidden`}
    >
      {children}
    </ul>
  );
}

function RowContent({
  leading,
  ...content
}: RowContentProps & { leading?: ReactNode }) {
  if (leading === undefined) {
    return <RowText {...content} />;
  }
  return (
    <span className="flex items-center gap-4">
      <span className="flex size-10 shrink-0 items-center justify-center text-ink">
        {leading}
      </span>
      <span className="block min-w-0 flex-1">
        <RowText {...content} />
      </span>
    </span>
  );
}

interface RowContentProps {
  title: ReactNode;
  titleClassName: string;
  arrow?: boolean;
  meta?: ReactNode;
  aside?: ReactNode;
  description?: ReactNode;
}

function RowText({
  title,
  titleClassName,
  meta,
  aside,
  description,
  arrow = false,
}: RowContentProps) {
  return (
    <>
      <span className="flex items-start justify-between gap-4">
        <span className={`min-w-0 ${titleClassName}`}>{title}</span>
        {aside === undefined && !arrow ? null : (
          <span className="flex shrink-0 items-center gap-3">
            {aside}
            {arrow ? (
              <span className="text-ink-muted transition-colors duration-200 ease-(--ease-smooth) group-hover:text-ink">
                <LinkArrow />
              </span>
            ) : null}
          </span>
        )}
      </span>
      {meta === undefined ? null : (
        <span className="mt-1 block t-small text-ink-muted">{meta}</span>
      )}
      {description === undefined ? null : (
        <span className="mt-2 block t-small">{description}</span>
      )}
    </>
  );
}

export function LinkListItem({
  href,
  leading,
  title,
  meta,
  aside,
  description,
}: {
  href?: string | undefined;
  leading?: ReactNode;
  title: ReactNode;
  meta?: ReactNode;
  aside?: ReactNode;
  description?: ReactNode;
}) {
  if (href === undefined) {
    return (
      <li className={ROW}>
        <RowContent
          leading={leading}
          title={title}
          titleClassName="t-title"
          meta={meta}
          aside={aside}
          description={description}
        />
      </li>
    );
  }
  return (
    <li>
      <Link
        href={href}
        className={`group ${ROW} hover:bg-surface focus-visible:-outline-offset-2`}
      >
        <RowContent
          leading={leading}
          title={title}
          titleClassName="t-title text-ink"
          arrow
          meta={meta}
          aside={aside}
          description={description}
        />
      </Link>
    </li>
  );
}
