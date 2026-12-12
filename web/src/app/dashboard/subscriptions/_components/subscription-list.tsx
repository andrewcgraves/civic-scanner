import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";

import { LinkArrow } from "@/components/ui/link-arrow";
import { STANDALONE_LINK_CLASS } from "@/components/ui/link-styles";
import { Button, buttonClass } from "@/components/ui/button";
import { MeetingTime } from "@/components/ui/date-time";
import { EmptyState } from "@/components/ui/empty-state";
import { routes } from "@/lib/routes";

import {
  MAX_SUBSCRIPTIONS,
  agencyName,
  formatLabel,
  type Subscription,
} from "../state";

import { PausedNotice } from "./paused-notice";
import { FailureStreak, StatusBadge } from "./subscription-status";
import { SubscriptionActions } from "./subscription-actions";

export function AddButton({ count }: { count: number }) {
  if (count >= MAX_SUBSCRIPTIONS) {
    return (
      <Button
        type="button"
        disabled
        aria-describedby="subscription-limit"
        className="w-full sm:w-auto"
      >
        Add a subscription
      </Button>
    );
  }
  return (
    <Link
      href={routes.newSubscription}
      className={buttonClass("secondary", "w-full sm:w-auto")}
    >
      Add a subscription
    </Link>
  );
}

function usage(count: number): string {
  if (count >= MAX_SUBSCRIPTIONS) {
    return `You are using all ${String(MAX_SUBSCRIPTIONS)}. Delete one to add another.`;
  }
  return `You are using ${String(count)} of ${String(MAX_SUBSCRIPTIONS)}.`;
}

function RowStatus({
  subscription,
  name,
}: {
  subscription: Subscription;
  name: string;
}) {
  if (subscription.status === "active") {
    return (
      <FailureStreak count={subscription.consecutiveFailedEvents} compact />
    );
  }
  if (subscription.status === "unknown") {
    return null;
  }
  if (subscription.pausedReason === "failed_deliveries") {
    return (
      <div className="pt-1">
        <PausedNotice
          id={subscription.id}
          agencyName={name}
          reason={subscription.pausedReason}
          pausedAt={subscription.pausedAt}
          compact
        />
      </div>
    );
  }
  if (subscription.pausedAt === null) {
    return null;
  }
  return (
    <p className="t-small text-ink-muted">
      You paused it on{" "}
      <MeetingTime value={subscription.pausedAt} format="short-date" />.
    </p>
  );
}

function PromptLine({ prompt }: { prompt: string | undefined }) {
  if (prompt === undefined || prompt.trim() === "") {
    return null;
  }
  return (
    <p className="line-clamp-2 max-w-[65ch] t-small">
      <span className="font-medium">Directed prompt:</span>{" "}
      <span className="text-ink-muted">{prompt}</span>
    </p>
  );
}

export function SubscriptionList({
  subscriptions,
  names,
  prompts = false,
}: {
  subscriptions: readonly Subscription[];
  names: ReadonlyMap<string, string>;
  prompts?: boolean;
}) {
  if (subscriptions.length === 0) {
    return (
      <EmptyState title="You have no subscriptions yet">
        Add one to get a webhook each time an agency posts a meeting or an
        agenda.{" "}
        <Link href={routes.newSubscription} className={STANDALONE_LINK_CLASS}>
          Add a subscription
          <LinkArrow />
        </Link>
      </EmptyState>
    );
  }
  return (
    <div className="space-y-4">
      <p id="subscription-limit" className="max-w-[65ch] text-ink-muted">
        {usage(subscriptions.length)}
      </p>
      <ul className="space-y-3 sm:space-y-0 sm:divide-y sm:divide-border sm:rounded-(--radius-card) sm:border sm:border-border sm:bg-white">
        {subscriptions.map((subscription) => {
          const name = agencyName(names, subscription.agency);
          const paused = subscription.status === "paused";
          const failing =
            paused && subscription.pausedReason === "failed_deliveries";
          return (
            <li
              key={subscription.id}
              className={`${CARD_CLASS} space-y-1.5 px-4 py-4 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-6 sm:py-5`}
            >
              <div className="flex flex-wrap items-center justify-between gap-2 sm:justify-start sm:gap-3">
                <h3 className="t-title">{name}</h3>
                <StatusBadge subscription={subscription} />
              </div>
              <p
                className={`t-small font-mono break-all ${paused ? "text-ink-muted" : "text-ink"}`}
              >
                {subscription.url}
              </p>
              <p className="t-small text-ink-muted">
                {formatLabel(subscription.format)} · added{" "}
                <MeetingTime
                  value={subscription.createdAt}
                  format="short-date"
                />{" "}
                · secret made{" "}
                <MeetingTime
                  value={subscription.secretRotatedAt}
                  format="short-date"
                />
              </p>
              {prompts ? <PromptLine prompt={subscription.prompt} /> : null}
              <RowStatus subscription={subscription} name={name} />
              <SubscriptionActions
                key={subscription.status}
                id={subscription.id}
                agency={subscription.agency}
                agencyName={name}
                url={subscription.url}
                paused={paused}
                statusButton={!failing && subscription.status !== "unknown"}
              />
            </li>
          );
        })}
      </ul>
      <p className="t-small text-ink-muted">
        Pausing and resuming take effect at once. To move a subscription to
        another agency, delete it and add a new one.
      </p>
    </div>
  );
}
