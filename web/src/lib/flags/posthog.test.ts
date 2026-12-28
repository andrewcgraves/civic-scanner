import { OpenFeature } from "@openfeature/server-sdk";
import { PostHog } from "posthog-node";
import { afterEach, describe, expect, it, vi } from "vitest";

import { askPostHog, PostHogProvider, type FlagReaders } from "./posthog";

type Answer = boolean | string;

function flagsResponse(flags: Record<string, Answer>) {
  return Response.json({
    flags: Object.fromEntries(
      Object.entries(flags).map(([key, value]) => [
        key,
        {
          key,
          enabled: value !== false,
          variant: typeof value === "string" ? value : null,
          reason: { code: "condition_match", description: "matched" },
          metadata: { id: 1, version: 1, payload: null },
        },
      ]),
    ),
    errorsWhileComputingFlags: false,
    requestId: "request-1",
  });
}

function stubPostHog(answer: (init?: RequestInit) => Promise<Response>) {
  const fetchMock = vi.fn((_url: string, init?: RequestInit) => answer(init));
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function requestsTo(fetchMock: ReturnType<typeof stubPostHog>) {
  return fetchMock.mock.calls.map(([url, init]) => ({
    url,
    body: JSON.parse(
      typeof init?.body === "string" ? init.body : "{}",
    ) as Record<string, unknown>,
  }));
}

function askAbout(distinctId: string) {
  const ask = askPostHog({
    key: "phc_test",
    host: "https://eu.i.posthog.com",
  });
  return () => ask(distinctId);
}

function noUserExpected(): never {
  throw new Error("no user's flags should be read");
}

async function flagsClient(
  site: FlagReaders["site"],
  user: FlagReaders["user"] = noUserExpected,
) {
  await OpenFeature.setProviderAndWait(
    "posthog-test",
    new PostHogProvider({ site, user }),
  );
  return OpenFeature.getClient("posthog-test");
}

afterEach(async () => {
  await OpenFeature.clearProviders();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("askPostHog", () => {
  it("reads every flag of the identity in one PostHog request", async () => {
    const fetchMock = stubPostHog(() =>
      Promise.resolve(
        flagsResponse({
          "new-search": true,
          "meeting-alerts": false,
          experiment: "variant-b",
        }),
      ),
    );

    const answers = await askAbout("anonymous")();

    expect(answers).toEqual({
      "new-search": true,
      "meeting-alerts": false,
      experiment: "variant-b",
    });
    const requests = requestsTo(fetchMock);
    expect(requests).toHaveLength(1);
    expect(requests[0]?.url).toMatch(/^https:\/\/eu\.i\.posthog\.com\/flags\//);
    expect(requests[0]?.body).toMatchObject({
      token: "phc_test",
      distinct_id: "anonymous",
    });
    expect(requests[0]?.body).not.toHaveProperty("flag_keys_to_evaluate");
  });

  it("asks PostHog again on every read and keeps no answers of its own", async () => {
    const fetchMock = stubPostHog(() =>
      Promise.resolve(flagsResponse({ "new-search": true })),
    );
    const ask = askAbout("anonymous");

    await ask();
    await ask();

    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("sends PostHog nothing but the flag request", async () => {
    vi.useFakeTimers();
    const fetchMock = stubPostHog(() =>
      Promise.resolve(flagsResponse({ "new-search": true })),
    );

    await askAbout("anonymous")();
    for (let second = 0; second < 60; second += 1) {
      await vi.advanceTimersByTimeAsync(1_000);
    }

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(requestsTo(fetchMock)[0]?.url).toContain("/flags/");
  });

  it("fails and reports it when PostHog answers with an error, without retrying", async () => {
    vi.useFakeTimers();
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const fetchMock = stubPostHog(() =>
      Promise.resolve(new Response("bad gateway", { status: 502 })),
    );

    const answers = askAbout("anonymous")();
    const settled = expect(answers).rejects.toThrow(
      "PostHog answered with no flags",
    );
    await vi.advanceTimersByTimeAsync(10_000);

    await settled;
    expect(fetchMock).toHaveBeenCalledOnce();
    expect(consoleError).toHaveBeenCalledWith(
      "Feature flags could not be evaluated",
      expect.anything(),
    );
  });

  it("fails when PostHog answers with no flags at all", async () => {
    stubPostHog(() => Promise.resolve(flagsResponse({})));

    await expect(askAbout("anonymous")()).rejects.toThrow(
      "PostHog answered with no flags",
    );
  });

  it("gives up on an unanswered request after half a second", async () => {
    vi.useFakeTimers();
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const fetchMock = stubPostHog(
      (init) =>
        new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => {
            reject(new DOMException("aborted", "AbortError"));
          });
        }),
    );

    const check = { settled: false, result: askAbout("anonymous")() };
    void check.result
      .catch(() => undefined)
      .finally(() => {
        check.settled = true;
      });
    await vi.advanceTimersByTimeAsync(400);
    expect(check.settled).toBe(false);
    await vi.advanceTimersByTimeAsync(200);

    expect(check.settled).toBe(true);
    await expect(check.result).rejects.toThrow();
    expect(fetchMock).toHaveBeenCalledOnce();
  });

  it("fails when the PostHog client throws", async () => {
    const failure = new Error("client bug");
    vi.spyOn(PostHog.prototype, "evaluateFlags").mockRejectedValue(failure);

    await expect(askAbout("anonymous")()).rejects.toBe(failure);
  });
});

describe("PostHogProvider", () => {
  it("answers each flag from one read of the answers", async () => {
    const read = vi.fn<FlagReaders["site"]>(() =>
      Promise.resolve({ "new-search": true, "meeting-alerts": false }),
    );
    const client = await flagsClient(read);

    const answers = await Promise.all([
      client.getBooleanValue("new-search", false),
      client.getBooleanValue("meeting-alerts", true),
    ]);

    expect(answers).toEqual([true, false]);
    expect(read).toHaveBeenCalledOnce();
  });

  it("reads the answers again once the last read is done", async () => {
    const read = vi
      .fn<FlagReaders["site"]>()
      .mockResolvedValueOnce({ "new-search": true })
      .mockResolvedValueOnce({ "new-search": false });
    const client = await flagsClient(read);

    expect(await client.getBooleanValue("new-search", false)).toBe(true);
    expect(await client.getBooleanValue("new-search", true)).toBe(false);
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("turns off a flag the answers do not include", async () => {
    const client = await flagsClient(() =>
      Promise.resolve({ "new-search": true }),
    );

    const details = await client.getBooleanDetails("new-search-v2", false);

    expect(details.value).toBe(false);
    expect(details.errorCode).toBe("FLAG_NOT_FOUND");
  });

  it("turns off a multivariate flag", async () => {
    const client = await flagsClient(() =>
      Promise.resolve({ "new-search": "variant-b" }),
    );

    const details = await client.getBooleanDetails("new-search", false);

    expect(details.value).toBe(false);
    expect(details.errorCode).toBe("TYPE_MISMATCH");
  });

  it("turns every flag off and reports it when there are no answers to read", async () => {
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const failure = new Error("PostHog answered with no flags");
    const client = await flagsClient(() => Promise.reject(failure));

    const details = await client.getBooleanDetails("new-search", false);

    expect(details.value).toBe(false);
    expect(details.errorCode).toBe("FLAG_NOT_FOUND");
    expect(consoleError).toHaveBeenCalledWith(
      "Feature flags could not be evaluated",
      failure,
    );
  });

  it("answers for the identity in the evaluation context", async () => {
    const client = await flagsClient(
      () => Promise.resolve({ "new-search": false }),
      (userId) => Promise.resolve({ "new-search": userId === "user_01" }),
    );

    expect(
      await client.getBooleanValue("new-search", false, {
        targetingKey: "user_01",
      }),
    ).toBe(true);
    expect(
      await client.getBooleanValue("new-search", false, {
        targetingKey: "user_02",
      }),
    ).toBe(false);
    expect(await client.getBooleanValue("new-search", true)).toBe(false);
  });

  it("shares one read between concurrent evaluations of one identity, never between two", async () => {
    const site = vi.fn<FlagReaders["site"]>(() =>
      Promise.resolve({ "new-search": false, "meeting-alerts": false }),
    );
    const user = vi.fn<FlagReaders["user"]>((userId) =>
      Promise.resolve({
        "new-search": userId === "user_01",
        "meeting-alerts": userId === "user_02",
      }),
    );
    const client = await flagsClient(site, user);
    const flagsOf = (context: { targetingKey?: string }) =>
      Promise.all([
        client.getBooleanValue("new-search", false, context),
        client.getBooleanValue("meeting-alerts", false, context),
      ]);

    const answers = await Promise.all([
      flagsOf({ targetingKey: "user_01" }),
      flagsOf({ targetingKey: "user_02" }),
      flagsOf({}),
    ]);

    expect(answers).toEqual([
      [true, false],
      [false, true],
      [false, false],
    ]);
    expect(user.mock.calls).toEqual([["user_01"], ["user_02"]]);
    expect(site).toHaveBeenCalledOnce();
  });

  it("falls back to the site-wide answers and reports it when a user's read fails", async () => {
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const failure = new Error("PostHog answered with no flags");
    const client = await flagsClient(
      () => Promise.resolve({ "new-search": true }),
      () => Promise.reject(failure),
    );

    expect(
      await client.getBooleanValue("new-search", false, {
        targetingKey: "user_01",
      }),
    ).toBe(true);
    expect(consoleError).toHaveBeenCalledExactlyOnceWith(
      "Feature flags could not be evaluated",
      failure,
    );
  });
});
