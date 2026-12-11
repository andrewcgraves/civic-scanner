"use client";

import { useRouter } from "next/navigation";
import { useActionState, useEffect, useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { FIELD_CLASS } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { MeetingTime } from "@/components/ui/date-time";
import { Notice } from "@/components/ui/notice";

import { readTest, sendTest } from "../actions";
import {
  DEFAULT_EVENT_TYPE,
  EVENT_LABELS,
  EVENT_TYPES,
  IDLE_TEST,
  TEST_POLLS,
  TEST_POLL_INTERVAL_MS,
  formatDuration,
  problem,
  type DeliveryAttempt,
  type TestState,
} from "../deliveries";

function Sent({ attempt }: { attempt: DeliveryAttempt }) {
  const sentAt = (
    <>
      Sent <MeetingTime value={attempt.startedAt} format="short-datetime" />.
    </>
  );
  if (attempt.succeeded) {
    return (
      <Notice
        title={
          <span className="flex items-center gap-2">
            <Badge tone="held">Delivered</Badge>
            Test delivered
          </span>
        }
      >
        Your endpoint answered {String(attempt.statusCode)} in{" "}
        {formatDuration(attempt.durationMs)}. {sentAt}
      </Notice>
    );
  }
  const why = problem(attempt.error);
  return (
    <div className="rounded-lg border border-error-line bg-error-surface px-4 py-3 text-error-ink">
      <p className="flex items-center gap-2 font-medium">
        <Badge tone="cancelled">Failed</Badge>
        Test not delivered
      </p>
      <p className="mt-1 text-sm">
        {attempt.statusCode === null ? (
          <>
            {why === undefined ? "There was no answer" : `No answer: ${why}`}.
          </>
        ) : (
          <>
            Your endpoint answered {String(attempt.statusCode)} in{" "}
            {formatDuration(attempt.durationMs)}. Any 2xx counts as delivered.
          </>
        )}{" "}
        {sentAt}
      </p>
    </div>
  );
}

function Outcome({ state, waiting }: { state: TestState; waiting: boolean }) {
  switch (state.kind) {
    case "queued":
      return (
        <Notice title="Test queued">
          Waiting for your endpoint to answer. This usually takes a few seconds.
        </Notice>
      );
    case "late":
      return (
        <Notice title="Test still queued">
          Its result will appear under Recent deliveries once it is sent.
        </Notice>
      );
    case "sent":
      return <Sent attempt={state.attempt} />;
    case "limited":
      return (
        <Notice title="You have sent 10 tests in the last minute">
          {waiting
            ? `You can send another in ${String(state.retryAfter)} seconds.`
            : "You can send another test now."}
        </Notice>
      );
    case "gone":
      return (
        <Notice tone="error">
          This subscription no longer exists. Reload the page to see your
          current subscriptions.
        </Notice>
      );
    case "upgrade":
      return (
        <Notice tone="error">
          Subscriptions need the paid plan. Start it again to send a test.
        </Notice>
      );
    case "unavailable":
      return (
        <Notice tone="error">
          The test could not be sent right now. Please try again later.
        </Notice>
      );
    case "idle":
      return null;
  }
}

export function SendTest({ id }: { id: string }) {
  const [state, send, sending] = useActionState(sendTest, IDLE_TEST);
  const [waited, setWaited] = useState<TestState | null>(null);
  const [polled, setPolled] = useState<{
    from: TestState;
    to: TestState;
  } | null>(null);
  const router = useRouter();
  const selectId = useId();

  useEffect(() => {
    if (state.kind !== "limited") {
      return undefined;
    }
    const timer = setTimeout(() => {
      setWaited(state);
    }, state.retryAfter * 1000);
    return () => {
      clearTimeout(timer);
    };
  }, [state]);

  useEffect(() => {
    if (state.kind !== "queued") {
      return undefined;
    }
    let stopped = false;
    let polls = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const poll = async () => {
      polls += 1;
      const next = await readTest(id, state.testId).catch(() => state);
      if (stopped) {
        return;
      }
      if (next.kind !== "queued") {
        setPolled({ from: state, to: next });
        if (next.kind === "sent") {
          router.refresh();
        }
        return;
      }
      if (polls >= TEST_POLLS) {
        setPolled({ from: state, to: { kind: "late" } });
        return;
      }
      timer = setTimeout(() => void poll(), TEST_POLL_INTERVAL_MS);
    };
    timer = setTimeout(() => void poll(), TEST_POLL_INTERVAL_MS);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [id, state, router]);

  const shown = polled?.from === state ? polled.to : state;
  const waiting = state.kind === "limited" && waited !== state;

  return (
    <div className="space-y-4">
      <form action={send} className="flex flex-wrap items-end gap-3">
        <input type="hidden" name="id" value={id} />
        <div>
          <label htmlFor={selectId} className="text-sm font-medium">
            Event
          </label>
          <select
            id={selectId}
            name="type"
            defaultValue={DEFAULT_EVENT_TYPE}
            disabled={sending}
            className={`${FIELD_CLASS} mt-1 sm:w-60`}
          >
            {EVENT_TYPES.map((type) => (
              <option key={type} value={type}>
                {EVENT_LABELS[type]}
              </option>
            ))}
          </select>
        </div>
        <Button
          type="submit"
          disabled={sending || waiting}
          aria-busy={sending}
          className="w-full sm:w-auto"
        >
          {sending ? "Sending…" : "Send a test"}
        </Button>
      </form>
      <div role="status">
        <Outcome state={shown} waiting={waiting} />
      </div>
    </div>
  );
}
