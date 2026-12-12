import type { ReactNode } from "react";

import { Breadcrumb, type BreadcrumbItem } from "./breadcrumb";

export function PageHeader({
  title,
  eyebrow,
  description,
  breadcrumb,
  children,
  after,
}: {
  title: ReactNode;
  eyebrow?: ReactNode;
  description?: ReactNode;
  breadcrumb?: readonly BreadcrumbItem[];
  children?: ReactNode;
  after?: ReactNode;
}) {
  return (
    <header className="mb-10 space-y-4">
      {breadcrumb === undefined ? null : <Breadcrumb items={breadcrumb} />}
      {eyebrow === undefined ? null : (
        <p className="t-label text-ink-muted">{eyebrow}</p>
      )}
      <h1 className="t-display text-balance">{title}</h1>
      {description === undefined ? null : (
        <p className="max-w-[65ch] t-lead text-ink-muted">{description}</p>
      )}
      {children === undefined ? null : (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 pt-1 text-ink-muted">
          {children}
        </div>
      )}
      {after}
    </header>
  );
}
