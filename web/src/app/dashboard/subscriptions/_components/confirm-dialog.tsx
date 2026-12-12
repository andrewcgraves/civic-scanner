"use client";

import { useEffect, useId, useRef, type ReactNode } from "react";

import { Button, type ButtonVariant } from "@/components/ui/button";

export function ConfirmDialog({
  triggerLabel,
  triggerAccessibleName,
  triggerVariant,
  title,
  children,
  confirmLabel,
  pendingLabel,
  cancelLabel,
  danger = false,
  action,
  pending,
  closeWhen,
  fields,
}: {
  triggerLabel: string;
  triggerAccessibleName: string;
  triggerVariant: ButtonVariant;
  title: string;
  children: ReactNode;
  confirmLabel: string;
  pendingLabel: string;
  cancelLabel: string;
  danger?: boolean;
  action: (formData: FormData) => void;
  pending: boolean;
  closeWhen: unknown;
  fields: Record<string, string>;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    dialog.current?.close();
  }, [closeWhen]);

  return (
    <>
      <Button
        type="button"
        aria-label={triggerAccessibleName}
        onClick={() => dialog.current?.showModal()}
        variant={triggerVariant}
      >
        {triggerLabel}
      </Button>
      <dialog
        ref={dialog}
        aria-labelledby={titleId}
        className="m-auto w-[min(30rem,calc(100%-2rem))] rounded-(--radius-card) border border-border bg-white p-6 text-ink shadow-(--shadow-panel) backdrop:bg-black/45 max-sm:mb-0 max-sm:w-full max-sm:max-w-none max-sm:rounded-b-none"
      >
        <form action={action} className="space-y-4">
          {Object.entries(fields).map(([name, value]) => (
            <input key={name} type="hidden" name={name} value={value} />
          ))}
          <h2 id={titleId} className="t-title">
            {title}
          </h2>
          <div className="space-y-3 text-ink-muted">{children}</div>
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button type="button" onClick={() => dialog.current?.close()}>
              {cancelLabel}
            </Button>
            <Button
              type="submit"
              disabled={pending}
              aria-busy={pending}
              variant={danger ? "danger" : "secondary"}
            >
              {pending ? pendingLabel : confirmLabel}
            </Button>
          </div>
        </form>
      </dialog>
    </>
  );
}
