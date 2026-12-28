import { gunzipSync } from "node:zlib";

import { PostHog } from "posthog-node";
import { afterEach, describe, expect, it, vi } from "vitest";

const PERSON = { id: "user_01", email: "person@example.com" };

async function loadReportPerson(key: string | undefined) {
  vi.stubEnv("NEXT_PUBLIC_POSTHOG_KEY", key);
  vi.stubEnv("NEXT_PUBLIC_POSTHOG_HOST", "https://eu.i.posthog.com");
  vi.resetModules();
  return (await import("./people")).reportPerson;
}

function stubPostHog(answer: (init?: RequestInit) => Promise<Response>) {
  const fetchMock = vi.fn((_url: string, init?: RequestInit) => answer(init));
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function delivered() {
  return Promise.resolve(Response.json({ results: {} }));
}

async function sentBody(init: RequestInit | undefined): Promise<unknown> {
  const body = await new Response(init?.body).arrayBuffer();
  return JSON.parse(gunzipSync(body).toString());
}

function captureErrorLog() {
  const consoleError = vi
    .spyOn(console, "error")
    .mockImplementation(() => undefined);
  return () => consoleError.mock.calls.map((call) => call.map(String).join());
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("reportPerson", () => {
  it("sends PostHog the user id and email, and nothing else about the person", async () => {
    const fetchMock = stubPostHog(delivered);
    const reportPerson = await loadReportPerson("phc_test");
    const signedInUser = {
      ...PERSON,
      firstName: "Person",
      lastName: "Example",
    };

    await reportPerson(signedInUser);

    expect(fetchMock).toHaveBeenCalledOnce();
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toMatch(/^https:\/\/eu\.i\.posthog\.com\//);
    expect(await sentBody(init)).toEqual({
      created_at: expect.any(String) as unknown,
      batch: [
        {
          event: "$identify",
          distinct_id: "user_01",
          uuid: expect.any(String) as unknown,
          timestamp: expect.any(String) as unknown,
          options: { process_person_profile: true },
          properties: {
            $set: { email: "person@example.com" },
            $geoip_disable: true,
            $is_server: true,
            $lib: "posthog-node",
            $lib_version: expect.any(String) as unknown,
          },
        },
      ],
    });
  });

  it("sends nothing without a PostHog key", async () => {
    const fetchMock = stubPostHog(delivered);
    const reportPerson = await loadReportPerson(undefined);

    await reportPerson(PERSON);

    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("logs a PostHog error without the person, and does not retry", async () => {
    const logged = captureErrorLog();
    const fetchMock = stubPostHog(() =>
      Promise.resolve(
        new Response(`rejected ${PERSON.id} ${PERSON.email}`, { status: 502 }),
      ),
    );
    const reportPerson = await loadReportPerson("phc_test");

    await expect(reportPerson(PERSON)).resolves.toBeUndefined();

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(logged()).toEqual([
      "A person could not be reported to PostHog: CaptureError",
    ]);
  });

  it("gives up on an unanswered request after three seconds", async () => {
    const logged = captureErrorLog();
    const fetchMock = stubPostHog(() => new Promise<Response>(() => undefined));
    const reportPerson = await loadReportPerson("phc_test");
    vi.useFakeTimers();

    const check = { settled: false };
    void reportPerson(PERSON).then(() => {
      check.settled = true;
    });
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledOnce();
    });
    await vi.advanceTimersByTimeAsync(2_500);
    expect(check.settled).toBe(false);
    await vi.advanceTimersByTimeAsync(600);

    expect(check.settled).toBe(true);
    expect(fetchMock).toHaveBeenCalledOnce();
    expect(logged()).toHaveLength(1);
  });

  it("does not reject when the PostHog client throws", async () => {
    const logged = captureErrorLog();
    vi.spyOn(PostHog.prototype, "identifyImmediate").mockRejectedValue(
      new TypeError(`cannot send ${PERSON.email}`),
    );
    const reportPerson = await loadReportPerson("phc_test");

    await expect(reportPerson(PERSON)).resolves.toBeUndefined();

    expect(logged()).toEqual([
      "A person could not be reported to PostHog: TypeError",
    ]);
  });
});
