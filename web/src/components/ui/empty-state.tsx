import type { ReactNode } from "react";

export function EmptyState({
  title,
  children,
}: {
  title: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="rounded-(--radius-card) border border-dashed border-border px-5 py-8 text-center">
      <p className="t-subhead">{title}</p>
      {children === undefined ? null : (
        <div className="mx-auto mt-2 max-w-[55ch] t-small text-ink-muted">
          {children}
        </div>
      )}
    </div>
  );
}
