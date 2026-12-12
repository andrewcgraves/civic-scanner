import type { ComponentProps } from "react";

const BASE =
  "inline-flex min-h-11 items-center justify-center rounded-md font-medium disabled:cursor-wait disabled:opacity-60";

const ROW =
  "border px-3 t-small sm:border-0 sm:bg-transparent sm:px-0.5 sm:underline sm:underline-offset-4";

const VARIANTS = {
  secondary: `${BASE} border border-border bg-white px-4 py-2 text-ink hover:bg-surface-muted`,
  primary: `${BASE} border border-primary bg-primary px-4 py-2 text-white hover:border-ink-muted hover:bg-ink-muted`,
  danger: `${BASE} border border-error-ink bg-error-ink px-4 py-2 text-white hover:opacity-90`,
  "danger-outline": `${BASE} border border-error-line px-4 py-2 text-error-ink hover:bg-error-surface`,
  row: `${BASE} ${ROW} border-border bg-white text-ink sm:decoration-coral`,
  "row-danger": `${BASE} ${ROW} border-error-line bg-white text-error-ink`,
  unstyled: "",
} as const;

export type ButtonVariant = keyof typeof VARIANTS;

export function buttonClass(variant: ButtonVariant, className = ""): string {
  return [VARIANTS[variant], className].filter(Boolean).join(" ");
}

export function Button({
  type,
  variant = "secondary",
  className,
  ...props
}: Omit<ComponentProps<"button">, "type"> & {
  type: "button" | "submit";
  variant?: ButtonVariant;
}) {
  return (
    <button
      {...props}
      type={type}
      className={buttonClass(variant, className)}
    />
  );
}
