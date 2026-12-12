import type { ReactNode } from "react";

const TONES = {
  error: "border-error-line bg-error-surface text-error-ink",
  info: "border-border bg-white text-ink",
} as const;

export function Notice({
  tone = "info",
  title,
  children,
}: {
  tone?: keyof typeof TONES;
  title?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div
      role={tone === "error" ? "alert" : undefined}
      className={`rounded-(--radius-card) border px-4 py-3 ${TONES[tone]}`}
    >
      {title === undefined ? null : <p className="t-subhead">{title}</p>}
      <div className={title === undefined ? undefined : "mt-1 t-small"}>
        {children}
      </div>
    </div>
  );
}

export function UnavailableNotice({ what }: { what: string }) {
  return (
    <Notice tone="error">
      {what} unavailable right now. Please try again later.
    </Notice>
  );
}
