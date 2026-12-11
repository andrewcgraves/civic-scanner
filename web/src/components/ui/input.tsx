import type { ComponentProps } from "react";

const FIELD =
  "block min-h-11 w-full rounded-md border border-line-strong px-3 py-2 text-ink aria-invalid:border-error-ink";

export const FIELD_CLASS = `${FIELD} bg-surface`;

export function Input({
  type = "text",
  readOnly,
  className,
  ...props
}: Omit<ComponentProps<"input">, "type"> & {
  type?:
    | "text"
    | "email"
    | "url"
    | "search"
    | "tel"
    | "number"
    | "password"
    | "date"
    | "time"
    | "datetime-local"
    | "month"
    | "week";
}) {
  return (
    <input
      {...props}
      type={type}
      readOnly={readOnly}
      className={[
        FIELD,
        readOnly ? "bg-surface-muted" : "bg-surface",
        className,
      ]
        .filter(Boolean)
        .join(" ")}
    />
  );
}
