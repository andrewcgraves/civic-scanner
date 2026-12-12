import type { ReactNode } from "react";

import { Breadcrumb, type BreadcrumbItem } from "./breadcrumb";

const COMPACT_TITLE = "text-[length:clamp(28px,4vw,40px)]";

export function PageHeader({
  title,
  eyebrow,
  description,
  breadcrumb,
  mark,
  children,
  after,
}: {
  title: ReactNode;
  eyebrow?: ReactNode;
  description?: ReactNode;
  breadcrumb?: readonly BreadcrumbItem[];
  mark?: ReactNode;
  children?: ReactNode;
  after?: ReactNode;
}) {
  const heading = (
    <h1
      className={`t-display text-balance ${mark === undefined ? "" : COMPACT_TITLE}`}
    >
      {title}
    </h1>
  );
  const links =
    children === undefined ? null : (
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 pt-1 text-ink-muted">
        {children}
      </div>
    );
  return (
    <header className="mb-10 space-y-4">
      {breadcrumb === undefined ? null : <Breadcrumb items={breadcrumb} />}
      {eyebrow === undefined ? null : (
        <p className="t-label text-ink-muted">{eyebrow}</p>
      )}
      {mark === undefined ? (
        heading
      ) : (
        <div className="flex items-center justify-between gap-6">
          <div className="min-w-0 space-y-4">
            {heading}
            {links}
          </div>
          <div className="shrink-0 text-ink">{mark}</div>
        </div>
      )}
      {description === undefined ? null : (
        <p className="max-w-[65ch] t-lead text-ink-muted">{description}</p>
      )}
      {mark === undefined ? links : null}
      {after}
    </header>
  );
}
