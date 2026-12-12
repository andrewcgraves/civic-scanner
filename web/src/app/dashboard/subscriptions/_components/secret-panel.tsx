"use client";

import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

type CopyState = "idle" | "copied" | "failed";

const COPY_NOTES: Record<CopyState, string> = {
  idle: "",
  copied: "The secret is on your clipboard.",
  failed: "It could not be copied. Select the secret and copy it yourself.",
};

export function SecretPanel({
  title,
  secret,
  children,
  footer,
}: {
  title: string;
  secret: string;
  children: ReactNode;
  footer: ReactNode;
}) {
  const panel = useRef<HTMLDivElement>(null);
  const [copy, setCopy] = useState<CopyState>("idle");
  const id = useId();
  const inputId = `${id}-secret`;
  const hintId = `${id}-hint`;
  const warningId = `${id}-warning`;

  useEffect(() => {
    panel.current?.focus();
  }, []);

  async function copySecret() {
    try {
      await navigator.clipboard.writeText(secret);
      setCopy("copied");
    } catch {
      setCopy("failed");
    }
  }

  return (
    <div
      ref={panel}
      role="status"
      tabIndex={-1}
      className={`${CARD_CLASS} space-y-4 px-5 py-5 sm:px-6`}
    >
      <div className="space-y-1">
        <p className="t-title">{title}</p>
        <div className="text-ink-muted">{children}</div>
      </div>
      <div>
        <label htmlFor={inputId} className="t-label text-ink">
          Signing secret
        </label>
        <p id={hintId} className="t-small text-ink-muted">
          Your receiver uses it to check that each webhook came from Civic
          Scanner.
        </p>
        <div className="mt-1 flex flex-col gap-2 sm:flex-row">
          <Input
            id={inputId}
            readOnly
            value={secret}
            spellCheck={false}
            autoComplete="off"
            onFocus={(event) => {
              event.currentTarget.select();
            }}
            aria-describedby={`${hintId} ${warningId}`}
            className="min-w-0 t-small font-mono sm:flex-1"
          />
          <Button type="button" onClick={() => void copySecret()}>
            {copy === "copied" ? "Copied" : "Copy secret"}
          </Button>
        </div>
        <p
          aria-live="polite"
          className={`mt-1 min-h-5 t-small ${copy === "failed" ? "text-error-ink" : "text-ink-muted"}`}
        >
          {COPY_NOTES[copy]}
        </p>
      </div>
      <div
        id={warningId}
        className="rounded-(--radius-card) border border-error-line bg-error-surface px-4 py-3 text-error-ink"
      >
        <p className="t-subhead">This is the only time the secret is shown</p>
        <p className="mt-1 t-small">
          Copy it now and store it where your receiver can read it. If it is
          lost, rotate the secret to get a new one.
        </p>
      </div>
      {footer}
    </div>
  );
}
