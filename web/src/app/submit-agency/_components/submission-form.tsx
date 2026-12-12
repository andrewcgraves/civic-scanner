"use client";

import Link from "next/link";
import { useActionState, useEffect, useRef, useState } from "react";

import { LinkArrow } from "@/components/ui/link-arrow";
import {
  SENTENCE_LINK_CLASS,
  STANDALONE_LINK_CLASS,
} from "@/components/ui/link-styles";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Notice } from "@/components/ui/notice";
import { routes } from "@/lib/routes";

import { submitAgency } from "../actions";
import {
  FIELD_LABELS,
  INITIAL_STATE,
  NAME_MAX_LENGTH,
  WEBSITE_MAX_LENGTH,
  type FieldErrors,
  type SubmissionField,
  type SubmissionState,
} from "../state";

function StatusNotice({ state }: { state: SubmissionState }) {
  switch (state.kind) {
    case "on-file":
      return (
        <Notice tone="error" title="This website is already on file">
          An agency with this website is already tracked or waiting for review,
          so there is no need to suggest it again.
        </Notice>
      );
    case "limit":
      return (
        <Notice tone="error" title="You have reached the limit for now">
          You already have several suggestions waiting for review. You can
          suggest more once they have been reviewed.
        </Notice>
      );
    case "closed":
      return (
        <Notice tone="error">
          Suggestions are not open right now. Please try again later.
        </Notice>
      );
    case "unavailable":
      return (
        <Notice tone="error">
          Your suggestion could not be sent right now. Please try again later.
        </Notice>
      );
    case "invalid":
      return (
        <Notice tone="error" title="Please correct the form">
          {state.message ?? (
            <ul className="list-disc pl-5">
              {(Object.keys(state.errors) as SubmissionField[]).map((field) => (
                <li key={field}>
                  <a href={`#${field}`} className={SENTENCE_LINK_CLASS}>
                    {FIELD_LABELS[field]}
                  </a>
                  : {state.errors[field]}
                </li>
              ))}
            </ul>
          )}
        </Notice>
      );
    case "idle":
    case "submitted":
      return null;
  }
}

function Field({
  field,
  hint,
  defaultValue,
  errors,
  maxLength,
  autoComplete,
  inputMode,
}: {
  field: SubmissionField;
  hint: string;
  defaultValue: string;
  errors: FieldErrors;
  maxLength: number;
  autoComplete: string;
  inputMode?: "url";
}) {
  const error = errors[field];
  const hintId = `${field}-hint`;
  const errorId = `${field}-error`;
  return (
    <div>
      <label htmlFor={field} className="t-label text-ink">
        {FIELD_LABELS[field]}
      </label>
      <p id={hintId} className="t-small text-ink-muted">
        {hint}
      </p>
      <Input
        id={field}
        name={field}
        required
        maxLength={maxLength}
        autoComplete={autoComplete}
        inputMode={inputMode}
        spellCheck={false}
        defaultValue={defaultValue}
        aria-invalid={error === undefined ? undefined : true}
        aria-describedby={error === undefined ? hintId : `${hintId} ${errorId}`}
        className="mt-1"
      />
      {error === undefined ? null : (
        <p id={errorId} className="mt-1 t-small text-error">
          {error}
        </p>
      )}
    </div>
  );
}

function SubmittedNotice({
  name,
  website,
  onAnother,
}: {
  name: string;
  website: string;
  onAnother: () => void;
}) {
  const announcement = useRef<HTMLDivElement>(null);
  useEffect(() => {
    announcement.current?.focus();
  }, []);
  return (
    <div className="space-y-4">
      <div ref={announcement} role="status" tabIndex={-1}>
        <Notice title="Thanks, your suggestion was sent">
          <p>
            {name} ({website}) is waiting for review. It will not appear on
            Civic Scanner unless it is approved.
          </p>
        </Notice>
      </div>
      <p>
        <Link
          href={routes.submitAgency}
          onClick={onAnother}
          className={STANDALONE_LINK_CLASS}
        >
          Suggest another agency
          <LinkArrow />
        </Link>
      </p>
    </div>
  );
}

export function SubmissionForm() {
  const [attempt, setAttempt] = useState(0);
  return (
    <Submission
      key={attempt}
      onAnother={() => {
        setAttempt((n) => n + 1);
      }}
    />
  );
}

function Submission({ onAnother }: { onAnother: () => void }) {
  const [state, formAction, pending] = useActionState(
    submitAgency,
    INITIAL_STATE,
  );

  if (state.kind === "submitted") {
    return (
      <SubmittedNotice
        name={state.name}
        website={state.website}
        onAnother={onAnother}
      />
    );
  }

  const errors = state.kind === "invalid" ? state.errors : {};
  return (
    <form action={formAction} className="max-w-xl space-y-6">
      <StatusNotice state={state} />
      <Field
        field="name"
        hint="The agency's official name, for example Orange County Transportation Authority."
        defaultValue={state.values.name}
        errors={errors}
        maxLength={NAME_MAX_LENGTH}
        autoComplete="organization"
      />
      <Field
        field="website"
        hint="The agency's own website, for example octa.net."
        defaultValue={state.values.website}
        errors={errors}
        maxLength={WEBSITE_MAX_LENGTH}
        autoComplete="url"
        inputMode="url"
      />
      <Button type="submit" disabled={pending} variant="primary">
        {pending ? "Sending…" : "Suggest this agency"}
      </Button>
    </form>
  );
}
