import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  TEST_POLLS,
  TEST_POLL_INTERVAL_MS,
  type DeliveryAttempt,
  type TestState,
} from "../deliveries";

const mocks = vi.hoisted(() => {
  const idle = (): TestState => ({ kind: "idle" });
  return {
    next: idle(),
    calls: [] as Record<string, unknown>[],
    reads: [] as [string, string][],
    logged: [] as TestState[],
    router: { refresh: vi.fn() },
  };
});

vi.mock("next/navigation", () => ({
  useRouter: () => mocks.router,
}));

vi.mock("../actions", () => ({
  sendTest: (_previous: TestState, formData: FormData) => {
    mocks.calls.push(Object.fromEntries(formData));
    return Promise.resolve(mocks.next);
  },
  readTest: (id: string, testId: string) => {
    mocks.reads.push([id, testId]);
    return Promise.resolve(mocks.logged.shift() ?? { kind: "queued", testId });
  },
}));

const { SendTest } = await import("./send-test");

const ID = "8b0e6c43-3f3b-4f39-9a31-2a1f7c1a9e10";
const TEST_ID = "5b1c7d2e-0000-4000-8000-000000000001";

function attempt(overrides: Partial<DeliveryAttempt> = {}): DeliveryAttempt {
  return {
    attempt: 1,
    startedAt: "2026-11-20T18:14:00Z",
    succeeded: true,
    statusCode: 200,
    durationMs: 182,
    error: null,
    ...overrides,
  };
}

async function poll() {
  await act(async () => {
    vi.advanceTimersByTime(TEST_POLL_INTERVAL_MS);
    await Promise.resolve();
  });
}

async function sendAndLog(logged: TestState) {
  vi.useFakeTimers();
  mocks.next = { kind: "queued", testId: TEST_ID };
  mocks.logged = [{ kind: "queued", testId: TEST_ID }, logged];
  render(<SendTest id={ID} />);
  await send();
  await poll();
  await poll();
}

async function send() {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Send a test" }));
    await Promise.resolve();
  });
}

describe("SendTest", () => {
  beforeEach(() => {
    mocks.next = { kind: "idle" };
    mocks.calls = [];
    mocks.reads = [];
    mocks.logged = [];
    mocks.router.refresh.mockClear();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("sends the chosen event type", async () => {
    render(<SendTest id={ID} />);
    const select = screen.getByLabelText("Event");
    expect(select).toHaveValue("agenda_published");
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Agenda published", "Agenda changed", "Transcript ready"]);

    fireEvent.change(select, { target: { value: "transcript_ready" } });
    await send();

    expect(mocks.calls).toEqual([{ id: ID, type: "transcript_ready" }]);
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("shows a queued test until the log has its result", async () => {
    vi.useFakeTimers();
    mocks.next = { kind: "queued", testId: TEST_ID };
    mocks.logged = [
      { kind: "queued", testId: TEST_ID },
      { kind: "sent", attempt: attempt() },
    ];
    render(<SendTest id={ID} />);

    await send();

    expect(screen.getByRole("status")).toHaveTextContent("Test queued");
    expect(mocks.reads).toEqual([]);

    await poll();
    expect(mocks.reads).toEqual([[ID, TEST_ID]]);
    expect(screen.getByRole("status")).toHaveTextContent("Test queued");
    expect(mocks.router.refresh).not.toHaveBeenCalled();

    await poll();
    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("Test delivered");
    expect(status).toHaveTextContent(
      /Your endpoint answered 200 in 182 ms\. Sent Fri, Nov 20, 2026, 10:14.AM PST\./,
    );
    expect(mocks.router.refresh).toHaveBeenCalledOnce();

    await poll();
    expect(mocks.reads).toHaveLength(2);
  });

  it("stops waiting for a test that is not logged in time", async () => {
    vi.useFakeTimers();
    mocks.next = { kind: "queued", testId: TEST_ID };
    render(<SendTest id={ID} />);

    await send();
    for (let i = 0; i < TEST_POLLS; i++) {
      await poll();
    }

    expect(mocks.reads).toHaveLength(TEST_POLLS);
    expect(screen.getByRole("status")).toHaveTextContent("Test still queued");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Its result will appear under Recent deliveries once it is sent.",
    );
    await poll();
    expect(mocks.reads).toHaveLength(TEST_POLLS);
    expect(mocks.router.refresh).not.toHaveBeenCalled();
  });

  it("shows a test the endpoint refused", async () => {
    await sendAndLog({
      kind: "sent",
      attempt: attempt({ succeeded: false, statusCode: 500, durationMs: 1204 }),
    });

    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("Test not delivered");
    expect(status).toHaveTextContent(
      "Your endpoint answered 500 in 1.2 s. Any 2xx counts as delivered.",
    );
  });

  it.each<[string | null, string]>([
    [
      "the test could not be signed; try again later",
      "No answer: the test could not be signed; try again later.",
    ],
    [null, "There was no answer."],
  ])("shows a test without an answer (%j)", async (error, text) => {
    await sendAndLog({
      kind: "sent",
      attempt: attempt({
        succeeded: false,
        statusCode: null,
        durationMs: 0,
        error,
      }),
    });

    expect(screen.getByRole("status")).toHaveTextContent(text);
  });

  it("explains a subscription that went away while the test waited", async () => {
    await sendAndLog({ kind: "gone" });

    expect(screen.getByRole("alert")).toHaveTextContent(/no longer exists/);
    expect(mocks.router.refresh).not.toHaveBeenCalled();
  });

  it("waits out the test limit before allowing another", async () => {
    vi.useFakeTimers();
    mocks.next = { kind: "limited", retryAfter: 42 };
    render(<SendTest id={ID} />);

    await send();

    expect(screen.getByRole("status")).toHaveTextContent(
      "You have sent 10 tests in the last minute",
    );
    expect(screen.getByRole("status")).toHaveTextContent(
      "You can send another in 42 seconds.",
    );
    expect(screen.getByRole("button", { name: "Send a test" })).toBeDisabled();

    act(() => {
      vi.advanceTimersByTime(42_000);
    });

    expect(screen.getByRole("status")).toHaveTextContent(
      "You can send another test now.",
    );
    expect(screen.getByRole("button", { name: "Send a test" })).toBeEnabled();
  });

  it.each<[TestState, RegExp]>([
    [{ kind: "gone" }, /no longer exists/],
    [{ kind: "upgrade" }, /need the paid plan/],
    [{ kind: "unavailable" }, /could not be sent right now/],
  ])("explains %j", async (state, text) => {
    mocks.next = state;
    render(<SendTest id={ID} />);

    await send();

    expect(screen.getByRole("alert")).toHaveTextContent(text);
  });
});
