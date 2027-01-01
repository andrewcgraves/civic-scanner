import { afterEach, describe, expect, it, vi } from "vitest";

import { agency, meetingDetail, meetingList } from "@/test-support/api";

const next = vi.hoisted(() => ({
  connection: vi.fn(() => Promise.resolve()),
  notFound: vi.fn(() => {
    throw new Error("NEXT_NOT_FOUND");
  }),
}));

vi.mock("next/server", () => ({ connection: next.connection }));
const visitor = vi.hoisted(() => ({
  id: undefined as string | undefined,
  read: vi.fn(),
}));

vi.mock("@/lib/auth/session", () => ({
  signedInUserId: () => Promise.resolve(visitor.id),
}));
vi.mock("@/lib/auth/api", () => ({ readApiAsUser: visitor.read }));
vi.mock("next/navigation", () => ({ notFound: next.notFound }));
vi.mock("next/headers", () => ({
  headers: () => Promise.resolve(new Headers({ "x-real-ip": "203.0.113.9" })),
}));

const AGENCY = agency();

const MEETING_ID = "ad3d45f8-3ca9-4831-af75-0cd359f2f44a";

const MEETING = meetingDetail({ id: MEETING_ID, agency: AGENCY });

async function loadWith(respond: (request: Request) => Promise<Response>) {
  const fetchMock = vi.fn(respond);
  vi.stubGlobal("fetch", fetchMock);
  vi.resetModules();
  const loaders = await import("./load");
  const requests = () => fetchMock.mock.calls.map(([request]) => request);
  return { ...loaders, requests };
}

const ok = (body: unknown) => () => Promise.resolve(Response.json(body));

const status = (code: number) => () =>
  Promise.resolve(Response.json({ code: "x", message: "x" }, { status: code }));

function nextOptions(request: Request | undefined): unknown {
  return (request as (Request & { next?: unknown }) | undefined)?.next;
}

function expectRevalidated(request: Request | undefined) {
  expect(request?.cache).not.toBe("no-store");
  expect(nextOptions(request)).toEqual({ revalidate: 300 });
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
  next.connection.mockClear();
  visitor.id = undefined;
  visitor.read.mockReset();
});

function answerTheVisitorWith(body: unknown) {
  const asked: string[] = [];
  visitor.id = "user_01";
  visitor.read.mockImplementation(
    async (
      call: (client: unknown) => Promise<unknown>,
      parse: (data: unknown) => unknown,
    ) => {
      await call({
        GET: (path: string) => {
          asked.push(path);
          return Promise.resolve({});
        },
      });
      const data = parse(body);
      return data === undefined ? { status: "failed" } : { status: "ok", data };
    },
  );
  return asked;
}

describe("API loaders", () => {
  it("load the agencies, revalidated every five minutes", async () => {
    const { loadAgencies, requests, PUBLIC_LIST_REVALIDATE_SECONDS } =
      await loadWith(ok({ agencies: [AGENCY] }));

    expect(await loadAgencies()).toEqual({ ok: true, data: [AGENCY] });
    const [request] = requests();
    expect(request?.url).toBe("http://localhost:8080/v1/agencies");
    expect(PUBLIC_LIST_REVALIDATE_SECONDS).toBe(300);
    expectRevalidated(request);
    expect(request?.signal).toBeInstanceOf(AbortSignal);
    expect(next.connection).not.toHaveBeenCalled();
  });

  it("use the fetch Next.js installs after the client has loaded", async () => {
    const { loadAgencies, requests } = await loadWith(
      ok({ agencies: [AGENCY] }),
    );
    const nextFetch = vi.fn<(request: Request) => Promise<Response>>(
      ok({ agencies: [AGENCY] }),
    );
    vi.stubGlobal("fetch", nextFetch);

    expect(await loadAgencies()).toEqual({ ok: true, data: [AGENCY] });
    expect(requests()).toEqual([]);
    expectRevalidated(nextFetch.mock.calls[0]?.[0]);
  });

  it("forward the visitor's address with the shared secret on uncached reads", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", "0123456789abcdef0123456789abcdef");
    const { loadMeeting, requests } = await loadWith(ok(MEETING));

    await loadMeeting(MEETING_ID);
    const [request] = requests();
    expect(request?.headers.get("x-visitor-address")).toBe("203.0.113.9");
    expect(request?.headers.get("x-visitor-secret")).toBe(
      "0123456789abcdef0123456789abcdef",
    );
  });

  it("forward no visitor address on cached list reads", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", "0123456789abcdef0123456789abcdef");
    const { loadAgencies, requests } = await loadWith(
      ok({ agencies: [AGENCY] }),
    );

    await loadAgencies();
    const [request] = requests();
    expect(request?.headers.get("x-visitor-address")).toBeNull();
    expect(request?.headers.get("x-visitor-secret")).toBeNull();
  });

  it("forward no visitor address without the shared secret", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", "");
    const { loadMeeting, requests } = await loadWith(ok(MEETING));

    await loadMeeting(MEETING_ID);
    const [request] = requests();
    expect(request?.headers.get("x-visitor-address")).toBeNull();
    expect(request?.headers.get("x-visitor-secret")).toBeNull();
  });

  it("load one agency by slug, revalidated every five minutes", async () => {
    const { loadAgency, requests } = await loadWith(ok(AGENCY));

    expect(await loadAgency("la-metro")).toEqual({ ok: true, data: AGENCY });
    expect(requests()[0]?.url).toBe(
      "http://localhost:8080/v1/agencies/la-metro",
    );
    expectRevalidated(requests()[0]);
    expect(next.connection).not.toHaveBeenCalled();
  });

  it("load a page of an agency's meetings with cursor and limit", async () => {
    const page = meetingList();
    const { loadAgencyMeetings, requests } = await loadWith(ok(page));

    expect(await loadAgencyMeetings("la-metro", "abc", 20)).toEqual({
      ok: true,
      data: page,
    });
    expect(requests()[0]?.url).toBe(
      "http://localhost:8080/v1/agencies/la-metro/meetings?cursor=abc&limit=20",
    );
    expectRevalidated(requests()[0]);
    expect(next.connection).not.toHaveBeenCalled();
  });

  it("load the first page of meetings without query parameters", async () => {
    const { loadAgencyMeetings, requests } = await loadWith(ok(meetingList()));

    await loadAgencyMeetings("la-metro");

    expect(requests()[0]?.url).toBe(
      "http://localhost:8080/v1/agencies/la-metro/meetings",
    );
  });

  it("load a meeting by id, uncached and dynamic", async () => {
    const { loadMeeting, requests } = await loadWith(ok(MEETING));

    expect(await loadMeeting(MEETING_ID)).toEqual({ ok: true, data: MEETING });
    const [request] = requests();
    expect(request?.url).toBe(
      `http://localhost:8080/v1/meetings/${MEETING_ID}`,
    );
    expect(request?.cache).toBe("no-store");
    expect(nextOptions(request)).toBeUndefined();
    expect(next.connection).toHaveBeenCalled();
  });

  it.each([404, 400])("call notFound on a %i", async (code) => {
    const { loadMeeting } = await loadWith(status(code));

    await expect(loadMeeting(MEETING_ID)).rejects.toThrow("NEXT_NOT_FOUND");
  });

  it.each(["", "LA-Metro", "../me", "a".repeat(101)])(
    "call notFound for the slug %j without a request",
    async (slug) => {
      const { loadAgency, loadAgencyMeetings, requests } = await loadWith(
        ok(AGENCY),
      );

      await expect(loadAgency(slug)).rejects.toThrow("NEXT_NOT_FOUND");
      await expect(loadAgencyMeetings(slug)).rejects.toThrow("NEXT_NOT_FOUND");
      expect(requests()).toHaveLength(0);
    },
  );

  it("call notFound for a meeting id that is not a UUID without a request", async () => {
    const { loadMeeting, requests } = await loadWith(ok({}));

    await expect(loadMeeting("../agencies")).rejects.toThrow("NEXT_NOT_FOUND");
    expect(requests()).toHaveLength(0);
  });

  it("call notFound for an uppercase meeting id without a request", async () => {
    const { loadMeeting, requests } = await loadWith(ok(MEETING));

    await expect(loadMeeting(MEETING_ID.toUpperCase())).rejects.toThrow(
      "NEXT_NOT_FOUND",
    );
    expect(requests()).toHaveLength(0);
  });

  it.each([
    ["agencies", { agencies: null }],
    ["meeting agency", { ...MEETING, agency: null }],
    ["meeting recordings", { ...MEETING, recordings: null }],
    ["meeting date", { ...MEETING, startsAt: "not a date" }],
    [
      "agenda fields",
      {
        ...MEETING,
        agenda: {
          version: 1,
          documentUrl: null,
          summary: 42,
          changeNote: null,
          foundAt: "2027-01-13T18:30:00Z",
        },
      },
    ],
  ])("report unavailable for malformed %s", async (_what, body) => {
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const { loadAgencies, loadMeeting } = await loadWith(ok(body));

    const result =
      "agencies" in body ? await loadAgencies() : await loadMeeting(MEETING_ID);

    expect(result).toEqual({ ok: false });
    expect(consoleError).toHaveBeenCalledWith(
      expect.stringMatching(/^API request failed: GET /),
      "unexpected response shape",
    );
  });

  it("give each request a timeout of REQUEST_TIMEOUT_MS", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const timeout = new AbortController();
    const timeoutSpy = vi
      .spyOn(AbortSignal, "timeout")
      .mockReturnValue(timeout.signal);
    const { loadAgency, REQUEST_TIMEOUT_MS } = await loadWith(
      (request) =>
        new Promise((_resolve, reject) => {
          request.signal.addEventListener("abort", () => {
            reject(request.signal.reason as Error);
          });
          timeout.abort(new DOMException("timed out", "TimeoutError"));
        }),
    );

    expect(await loadAgency("la-metro")).toEqual({ ok: false });
    expect(timeoutSpy).toHaveBeenCalledWith(REQUEST_TIMEOUT_MS);
    expect(REQUEST_TIMEOUT_MS).toBe(10_000);
  });

  it("stop a request when the shared deadline passes", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const deadline = new AbortController();
    deadline.abort(new DOMException("deadline", "TimeoutError"));
    const { loadAgencyMeetings, requests } = await loadWith((request) =>
      request.signal.aborted
        ? Promise.reject(request.signal.reason as Error)
        : ok(meetingList())(),
    );

    expect(
      await loadAgencyMeetings("la-metro", "c1", undefined, deadline.signal),
    ).toEqual({ ok: false });
    expect(requests()).toHaveLength(1);
  });

  it("report unavailable on a server error", async () => {
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const { loadAgencies } = await loadWith(status(503));

    expect(await loadAgencies()).toEqual({ ok: false });
    expect(consoleError).toHaveBeenCalledWith(
      "API request failed: GET /agencies",
      503,
    );
  });

  it("report unavailable when the API is unreachable", async () => {
    const failure = new TypeError("fetch failed");
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const { loadAgency } = await loadWith(() => Promise.reject(failure));

    expect(await loadAgency("la-metro")).toEqual({ ok: false });
    expect(consoleError).toHaveBeenCalledWith(
      "API request failed: GET /agencies/{slug}",
      failure,
    );
  });
});

describe("pages of an agency hidden from the public", () => {
  type Loaders = Awaited<ReturnType<typeof loadWith>>;

  const reads: [
    string,
    (loaders: Loaders) => Promise<unknown>,
    unknown,
    string,
  ][] = [
    [
      "the agency",
      ({ loadAgency }) => loadAgency("sandag"),
      AGENCY,
      "/agencies/{slug}",
    ],
    [
      "its meetings",
      ({ loadAgencyMeetingsForVisitor }) =>
        loadAgencyMeetingsForVisitor("sandag"),
      meetingList(),
      "/agencies/{slug}/meetings",
    ],
    [
      "a meeting",
      ({ loadMeeting }) => loadMeeting(MEETING_ID),
      MEETING,
      "/meetings/{id}",
    ],
  ];

  it.each(reads)(
    "show %s to a signed-in visitor the API lets see it",
    async (_what, read, body, path) => {
      const asked = answerTheVisitorWith(body);

      expect(await read(await loadWith(status(404)))).toEqual({
        ok: true,
        data: body,
      });
      expect(asked).toEqual([path]);
    },
  );

  it.each(reads)(
    "are not found for %s when the API hides it from the signed-in visitor too",
    async (_what, read) => {
      visitor.id = "user_02";
      visitor.read.mockResolvedValue({ status: "not-found" });

      await expect(read(await loadWith(status(404)))).rejects.toThrow(
        "NEXT_NOT_FOUND",
      );
    },
  );

  it.each(reads)(
    "are not found for %s when the visitor is signed out, without asking again",
    async (_what, read) => {
      await expect(read(await loadWith(status(404)))).rejects.toThrow(
        "NEXT_NOT_FOUND",
      );
      expect(visitor.read).not.toHaveBeenCalled();
    },
  );

  it("never read a public agency as the visitor", async () => {
    visitor.id = "user_01";
    const { loadAgency } = await loadWith(ok(AGENCY));

    expect(await loadAgency("la-metro")).toEqual({ ok: true, data: AGENCY });
    expect(visitor.read).not.toHaveBeenCalled();
  });

  it("never read the shared lists as the visitor", async () => {
    visitor.id = "user_01";
    const { loadAgencyMeetings } = await loadWith(status(404));

    await expect(loadAgencyMeetings("sandag")).rejects.toThrow(
      "NEXT_NOT_FOUND",
    );
    expect(visitor.read).not.toHaveBeenCalled();
  });
});
