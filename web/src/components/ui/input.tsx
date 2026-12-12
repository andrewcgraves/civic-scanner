import { FIELD_INPUT_CLASS } from "@andrewcgraves/a-theme/recipes";
import type { ComponentProps } from "react";

import { TOUCH_HEIGHT_CLASS } from "./button";

const FIELD_STATES =
  "block w-full aria-invalid:border-error pointer-coarse:text-[16px]";

export const FIELD_CLASS = `${FIELD_INPUT_CLASS} ${TOUCH_HEIGHT_CLASS} ${FIELD_STATES}`;

export const TEXTAREA_CLASS = `${FIELD_INPUT_CLASS.replace("h-8 ", "")} ${FIELD_STATES} py-1.5`;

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
        FIELD_CLASS,
        readOnly ? "read-only:bg-surface" : undefined,
        className,
      ]
        .filter(Boolean)
        .join(" ")}
    />
  );
}
