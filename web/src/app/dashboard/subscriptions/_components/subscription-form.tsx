"use client";

import Link from "next/link";
import { useActionState } from "react";

import { LinkArrow } from "@/components/ui/link-arrow";
import {
  SENTENCE_LINK_CLASS,
  STANDALONE_LINK_CLASS,
} from "@/components/ui/link-styles";
import { Button, buttonClass } from "@/components/ui/button";
import { FIELD_CLASS, Input } from "@/components/ui/input";
import { Notice } from "@/components/ui/notice";
import { routes } from "@/lib/routes";

import { createSubscription, updateSubscription } from "../actions";
import {
  FIELD_LABELS,
  URL_MAX_LENGTH,
  initialForm,
  type FieldErrors,
  type FormState,
  type SubscriptionField,
} from "../state";

import { FormatField } from "./format-field";
import { PromptField } from "./prompt-field";
import { SecretPanel } from "./secret-panel";

interface AgencyOption {
  slug: string;
  name: string;
}

export type FormMode =
  | { kind: "create"; agencies: readonly AgencyOption[] }
  | {
      kind: "edit";
      id: string;
      agency: string;
      agencyName: string;
      url: string;
      format: string;
      template?: string | null;
      prompt?: string;
    };

const URL_HINT = "An https address on a public host, up to 2,048 characters.";

function Problem({ state, mode }: { state: FormState; mode: FormMode }) {
  switch (state.kind) {
    case "invalid":
      return (
        <Notice tone="error" title="Please correct the form">
          {state.message ?? (
            <ul className="list-disc pl-5">
              {(Object.keys(state.errors) as SubscriptionField[]).map(
                (field) => (
                  <li key={field}>
                    <a href={`#${field}`} className={SENTENCE_LINK_CLASS}>
                      {FIELD_LABELS[field]}
                    </a>
                    : {state.errors[field]}
                  </li>
                ),
              )}
            </ul>
          )}
        </Notice>
      );
    case "duplicate":
      return (
        <Notice tone="error" title="You already follow this agency at this URL">
          Use another URL, or edit the existing subscription.
        </Notice>
      );
    case "limit":
      return (
        <Notice tone="error" title="You have reached the limit">
          You can have at most 25 subscriptions. Delete one to add another.
        </Notice>
      );
    case "upgrade":
      return (
        <Notice tone="error" title="Subscriptions need the paid plan">
          Your plan has changed. Start the paid plan again from your{" "}
          <Link href={routes.dashboard} className={SENTENCE_LINK_CLASS}>
            dashboard
          </Link>{" "}
          to use subscriptions.
        </Notice>
      );
    case "gone":
      return (
        <Notice tone="error">
          {mode.kind === "create"
            ? "Subscriptions are not available to your account right now."
            : "This subscription no longer exists."}{" "}
          <Link href={routes.subscriptions} className={STANDALONE_LINK_CLASS}>
            <LinkArrow direction="back" />
            Back to subscriptions
          </Link>
        </Notice>
      );
    case "unavailable":
      return (
        <Notice tone="error">
          The subscription could not be saved right now. Please try again later.
        </Notice>
      );
    case "created":
    case "idle":
      return null;
  }
}

function describedBy(hintId: string, error: string | undefined, field: string) {
  return error === undefined ? hintId : `${hintId} ${field}-error`;
}

function FieldError({
  field,
  errors,
}: {
  field: SubscriptionField;
  errors: FieldErrors;
}) {
  const error = errors[field];
  return error === undefined ? null : (
    <p id={`${field}-error`} className="mt-1 t-small text-error">
      {error}
    </p>
  );
}

function CreatedPanel({
  state,
  names,
}: {
  state: Extract<FormState, { kind: "created" }>;
  names: ReadonlyMap<string, string>;
}) {
  return (
    <SecretPanel
      title="Subscription added"
      secret={state.secret}
      footer={
        <div className="flex flex-col items-start gap-2 sm:flex-row sm:items-center sm:gap-4">
          <Link
            href={routes.subscriptions}
            className={buttonClass("secondary")}
          >
            Back to subscriptions
          </Link>
          <p className="t-small text-ink-muted">
            Leaving this page hides the secret for good.
          </p>
        </div>
      }
    >
      {names.get(state.agency) ?? state.agency} will send to{" "}
      <span className="font-mono break-all text-ink">{state.url}</span>.
    </SecretPanel>
  );
}

export function SubscriptionForm({
  mode,
  prompts = false,
}: {
  mode: FormMode;
  prompts?: boolean;
}) {
  const [state, formAction, pending] = useActionState(
    mode.kind === "create" ? createSubscription : updateSubscription,
    initialForm(
      mode.kind === "create"
        ? { agency: mode.agencies[0]?.slug ?? "" }
        : {
            agency: mode.agency,
            url: mode.url,
            format: mode.format,
            template: mode.template ?? "",
            ...(mode.prompt === undefined ? {} : { prompt: mode.prompt }),
          },
    ),
  );

  if (state.kind === "created") {
    const names = new Map(
      mode.kind === "create"
        ? mode.agencies.map((agency) => [agency.slug, agency.name])
        : [],
    );
    return <CreatedPanel state={state} names={names} />;
  }

  const errors = state.kind === "invalid" ? state.errors : {};
  const { values } = state;
  const submitLabel =
    mode.kind === "create" ? "Add subscription" : "Save changes";

  return (
    <div className="space-y-6">
      <Problem state={state} mode={mode} />
      <form
        key={JSON.stringify(values)}
        action={formAction}
        className="space-y-6"
      >
        {mode.kind === "create" ? (
          <div>
            <label htmlFor="agency" className="t-label text-ink">
              {FIELD_LABELS.agency}
            </label>
            <p id="agency-hint" className="t-small text-ink-muted">
              You get a webhook each time this agency posts a meeting or an
              agenda.
            </p>
            <select
              id="agency"
              name="agency"
              required
              defaultValue={values.agency}
              aria-invalid={errors.agency === undefined ? undefined : true}
              aria-describedby={describedBy(
                "agency-hint",
                errors.agency,
                "agency",
              )}
              className={`${FIELD_CLASS} mt-1`}
            >
              {mode.agencies.map((agency) => (
                <option key={agency.slug} value={agency.slug}>
                  {agency.name}
                </option>
              ))}
            </select>
            <FieldError field="agency" errors={errors} />
          </div>
        ) : (
          <div>
            <input type="hidden" name="id" value={mode.id} />
            <input type="hidden" name="agency" value={mode.agency} />
            <p className="t-label text-ink">{FIELD_LABELS.agency}</p>
            <p className="mt-1">{mode.agencyName}</p>
            <p className="t-small text-ink-muted">
              The agency cannot be changed. To follow another one, add a new
              subscription.
            </p>
          </div>
        )}
        <div>
          <label htmlFor="url" className="t-label text-ink">
            {FIELD_LABELS.url}
          </label>
          <p id="url-hint" className="t-small text-ink-muted">
            {URL_HINT}
          </p>
          <Input
            id="url"
            name="url"
            inputMode="url"
            required
            maxLength={URL_MAX_LENGTH}
            autoComplete="off"
            spellCheck={false}
            placeholder="https://example.com/hooks"
            defaultValue={values.url}
            aria-invalid={errors.url === undefined ? undefined : true}
            aria-describedby={describedBy("url-hint", errors.url, "url")}
            className="mt-1 font-mono"
          />
          <FieldError field="url" errors={errors} />
        </div>
        <FormatField
          defaultFormat={values.format}
          defaultTemplate={values.template}
          savedProblem={
            state.kind === "invalid" ? state.templateProblem : undefined
          }
          error={errors.format}
          agency={values.agency}
          agencies={
            mode.kind === "create"
              ? mode.agencies
              : [{ slug: mode.agency, name: mode.agencyName }]
          }
          keepsTemplate={mode.kind === "edit"}
        />
        {prompts ? (
          <PromptField
            defaultValue={values.prompt}
            error={errors.prompt}
            editing={mode.kind === "edit"}
          />
        ) : null}
        <div className="flex flex-col items-stretch gap-3 sm:flex-row sm:items-center sm:gap-4">
          <Button type="submit" disabled={pending} aria-busy={pending}>
            {pending ? "Saving…" : submitLabel}
          </Button>
          <Link
            href={routes.subscriptions}
            className={buttonClass("row", "justify-center")}
          >
            Cancel
          </Link>
        </div>
        <p className="t-small text-ink-muted">
          {mode.kind === "create"
            ? "Its signing secret is shown once, right after you add it."
            : "Changing the URL keeps the same signing secret."}
        </p>
      </form>
    </div>
  );
}
