import {
  DESTRUCTIVE_BUTTON_CLASS,
  HIT_AREA_CLASS,
  PRIMARY_BUTTON_CLASS,
  SECONDARY_BUTTON_CLASS,
  TEXT_BUTTON_CLASS,
} from "@andrewcgraves/a-theme/recipes";
import type { ComponentProps } from "react";

export const TOUCH_HEIGHT_CLASS = "pointer-coarse:h-11";

const ROW = `${TEXT_BUTTON_CLASS} ${HIT_AREA_CLASS}`;

const VARIANTS = {
  secondary: `${SECONDARY_BUTTON_CLASS} ${TOUCH_HEIGHT_CLASS}`,
  primary: `${PRIMARY_BUTTON_CLASS} ${TOUCH_HEIGHT_CLASS}`,
  danger: `${DESTRUCTIVE_BUTTON_CLASS} ${TOUCH_HEIGHT_CLASS}`,
  row: ROW,
  "row-danger": ROW.replace("text-ink", "text-error"),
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
