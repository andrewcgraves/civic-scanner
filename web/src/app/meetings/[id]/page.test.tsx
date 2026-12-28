import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { MeetingDetail } from "@/lib/api/client";
import { fakeAudio } from "@/test-support/audio";

import { AI_NOTE } from "./_components/meeting-sections";

const next = vi.hoisted(() => ({
  flagsOn: new Set<string>(),
  notFound: vi.fn(() => {
    throw new Error("NEXT_NOT_FOUND");
  }),
}));

vi.mock("next/server", () => ({ connection: () => Promise.resolve() }));
vi.mock("next/navigation", () => ({ notFound: next.notFound }));
vi.mock("@/lib/flags/server", () => ({
  isFlagEnabled: (flag: string) => Promise.resolve(next.flagsOn.has(flag)),
  requireFlag: (flag: string) => {
    if (!next.flagsOn.has(flag)) {
      next.notFound();
    }
    return Promise.resolve();
  },
}));

const MEETING_ID = "ad3d45f8-3ca9-4831-af75-0cd359f2f44a";

const MEETING: MeetingDetail = {
  id: MEETING_ID,
  agency: {
    id: "6e37b2a6-08c1-4ac7-9374-a859aa9fb342",
    slug: "la-metro",
    name: "LA Metro",
    website: "https://www.metro.net",
  },
  title: "Regular Board Meeting",
  startsAt: "2027-01-20T17:00:00Z",
  status: "scheduled",
  sourceUrl: "https://metro.legistar.com/MeetingDetail.aspx?ID=1",
  agenda: {
    version: 1,
    documentUrl: "https://metro.legistar.com/agenda.pdf",
    summary: "The board will vote on the budget.",
    changeNote: null,
    foundAt: "2027-01-13T18:30:00Z",
  },
  recordings: [],
};

const ALL_FLAGS = "meeting-pages,agency-pages";
const WITH_TRANSCRIPTS = `${ALL_FLAGS},meeting-transcripts`;

const WITH_AUDIO = `${WITH_TRANSCRIPTS},meeting-audio`;

const HELD: MeetingDetail = {
  ...MEETING,
  startsAt: "2027-01-08T17:00:00Z",
  status: "held",
  agenda: {
    version: 2,
    documentUrl: "https://metro.legistar.com/agenda-v2.pdf",
    summary: "The board will vote on the budget.",
    changeNote: "Item 9 was added.",
    foundAt: "2027-01-06T18:30:00Z",
    firstFoundAt: "2027-01-02T18:30:00Z",
  },
  recordings: [
    {
      sourceUrl: "https://metro.granicus.com/player/clip/1",
      foundAt: "2027-01-08T23:00:00Z",
      transcript: {
        summary: "The board approved the budget.",
        readyAt: "2027-01-09T03:00:00Z",
        segments: [{ startMs: 0, endMs: 4000, text: "Good morning." }],
      },
    },
  ],
};

function withAudio(meeting: MeetingDetail): MeetingDetail {
  return {
    ...meeting,
    recordings: meeting.recordings.map((recording) => ({
      ...recording,
      audioPath: "/recordings/r1/audio",
    })),
  };
}

const TWICE: MeetingDetail = {
  ...HELD,
  recordings: [...HELD.recordings, ...HELD.recordings],
};

const LONG: MeetingDetail = {
  ...HELD,
  recordings: HELD.recordings.map((recording) => ({
    ...recording,
    transcript: {
      summary: "The board approved the budget.",
      segments: [
        { startMs: 1_000_500, endMs: 1_004_000, text: "Item two." },
        { startMs: 2000, endMs: 4000, text: "Good morning." },
        { startMs: -1, endMs: 0, text: "Lost words." },
        { startMs: 5000, endMs: 6000, text: "  " },
        { startMs: 9000, endMs: 12_000, text: "Call the roll." },
        { startMs: 95_000, endMs: 99_000, text: "Item one." },
      ],
    },
  })),
};

const TWICE_LONG = [...LONG.recordings, ...LONG.recordings];

const NOW = new Date("2027-01-15T12:00:00Z");
const PASSED = { ...MEETING, startsAt: "2027-01-15T11:59:59Z" };

function freezeClock() {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(NOW);
}

function respondWith(body: unknown, status = 200) {
  return () => Promise.resolve(Response.json(body, { status }));
}

async function loadPage(flags: string, fetchImpl: typeof fetch) {
  next.flagsOn = new Set(flags.split(","));
  const fetchMock = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchMock);
  vi.resetModules();
  const page = await import("./page");
  const params = Promise.resolve({ id: MEETING_ID });
  return { ...page, params, fetchMock };
}

function timeline(): string[] {
  const list = screen.getByRole("list", { name: "Timeline" });
  return within(list)
    .getAllByRole("listitem")
    .map((item) =>
      Array.from(item.querySelectorAll("p"), (line) => line.textContent).join(
        " ",
      ),
    );
}

async function renderPage(
  fetchImpl: typeof fetch = respondWith(MEETING),
  flags = ALL_FLAGS,
) {
  const {
    default: MeetingPage,
    params,
    fetchMock,
  } = await loadPage(flags, fetchImpl);
  render(await MeetingPage({ params }));
  return fetchMock;
}

describe("MeetingPage", () => {
  beforeEach(freezeClock);

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("shows the meeting header from the API", async () => {
    const fetchMock = await renderPage();

    expect(
      screen.getByRole("heading", { level: 1, name: "Regular Board Meeting" }),
    ).toBeVisible();
    expect(screen.queryByText("Scheduled")).not.toBeInTheDocument();
    expect(
      screen.getByText("Wednesday, January 20, 2027 at 9:00 AM PST"),
    ).toHaveAttribute("dateTime", "2027-01-20T17:00:00Z");
    expect(timeline()).toEqual([
      "Latest: Agenda found Wed, Jan 13, 2027",
      "Not yet: Meeting Wed, Jan 20, 2027",
    ]);
    expect(
      screen.getByRole("link", { name: /LA Metro's meeting page/ }),
    ).toHaveAttribute("href", MEETING.sourceUrl);
    expect(screen.getByText(AI_NOTE.agenda)).toBeVisible();
    expect(
      screen.queryByText(/cancelled this meeting/),
    ).not.toBeInTheDocument();
    const [request] = fetchMock.mock.calls[0] ?? [];
    expect((request as Request).url).toBe(
      `http://localhost:8080/v1/meetings/${MEETING_ID}`,
    );
  });

  it("links the agency in the breadcrumb when agency pages are on", async () => {
    await renderPage();

    const trail = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(
      within(trail).getByRole("link", { name: "Agencies" }),
    ).toHaveAttribute("href", "/agencies");
    expect(
      within(trail).getByRole("link", { name: "LA Metro" }),
    ).toHaveAttribute("href", "/agencies/la-metro");
    expect(within(trail).getByText("Regular Board Meeting")).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("names the agency without a link when agency pages are off", async () => {
    await renderPage(respondWith(MEETING), "meeting-pages");

    const trail = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(
      within(trail).queryByRole("link", { name: "LA Metro" }),
    ).not.toBeInTheDocument();
    expect(within(trail).getByText("LA Metro")).toBeInTheDocument();
    expect(within(trail).getByRole("link", { name: "Agencies" })).toBeVisible();
  });

  it("leaves out the agency's meeting link when there is no source URL", async () => {
    await renderPage(respondWith({ ...MEETING, sourceUrl: undefined }));

    expect(screen.queryByText(/meeting page/)).not.toBeInTheDocument();
  });

  it("leaves out the agency's meeting link when its address is not a web link", async () => {
    await renderPage(
      respondWith({ ...MEETING, sourceUrl: "data:text/html,<p>x</p>" }),
    );

    expect(screen.queryByText(/meeting page/)).not.toBeInTheDocument();
  });

  it("encodes the agency slug in the breadcrumb link", async () => {
    await renderPage(
      respondWith({
        ...MEETING,
        agency: { ...MEETING.agency, slug: "../../x?y=<z>#w" },
      }),
    );

    const trail = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(
      within(trail).getByRole("link", { name: "LA Metro" }),
    ).toHaveAttribute("href", "/agencies/..%2F..%2Fx%3Fy%3D%3Cz%3E%23w");
  });

  it("shows an unknown status neutrally and does not call it cancelled", async () => {
    await renderPage(respondWith({ ...MEETING, status: "postponed" }));

    expect(timeline()).toContain(
      "Latest: Meeting: Postponed Wed, Jan 20, 2027",
    );
    expect(screen.queryByText(/cancelled/i)).not.toBeInTheDocument();
  });

  it("shows a scheduled meeting whose date has passed as date passed, without calling it upcoming or held", async () => {
    await renderPage(respondWith(PASSED), WITH_TRANSCRIPTS);

    expect(timeline()).toEqual([
      "Done: Agenda found Wed, Jan 13, 2027",
      "Latest: Meeting date passed Fri, Jan 15, 2027. Not confirmed",
      "Not yet: Recording Not found yet",
      "Not yet: Transcript and summary After the recording",
    ]);
    expect(
      screen.getByText(
        "The date of this meeting has passed, and Agendawire has no confirmation from LA Metro's site that it took place.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("No recording found")).toBeVisible();
    expect(screen.queryByText(/Meeting held/)).not.toBeInTheDocument();
  });

  it("keeps a scheduled meeting starting exactly now scheduled", async () => {
    await renderPage(respondWith({ ...MEETING, startsAt: NOW.toISOString() }));

    expect(timeline()).toContain("Not yet: Meeting Fri, Jan 15, 2027");
    expect(screen.queryByText(/date of this meeting has passed/)).toBeNull();
  });

  it.each([
    ["held", "Latest: Meeting held Fri, Jan 15, 2027"],
    ["cancelled", "Stopped: Cancelled Date not recorded"],
  ] as const)(
    "marks a past %s meeting on the timeline and does not say its date passed",
    async (status, step) => {
      await renderPage(respondWith({ ...PASSED, status }));

      expect(timeline()).toContain(step);
      expect(screen.queryByText(/date passed/i)).not.toBeInTheDocument();
      expect(screen.queryByText(/date of this meeting has passed/)).toBeNull();
    },
  );

  it("says plainly that a cancelled meeting is cancelled and when", async () => {
    await renderPage(
      respondWith({
        ...MEETING,
        status: "cancelled",
        cancelledAt: "2027-01-14T20:00:00Z",
      }),
      WITH_TRANSCRIPTS,
    );

    expect(timeline()).toEqual([
      "Done: Agenda found Wed, Jan 13, 2027",
      "Stopped: Cancelled Thu, Jan 14, 2027",
    ]);
    expect(
      screen.getByText(
        /LA Metro cancelled this meeting\. It had been scheduled for/,
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Recording and transcript" }),
    ).not.toBeInTheDocument();
  });

  it("shows the agenda first and then the recording section while there is no transcript", async () => {
    await renderPage(respondWith(MEETING), WITH_TRANSCRIPTS);

    const agenda = screen.getByRole("region", { name: "Agenda" });
    expect(
      within(agenda).getByText("The board will vote on the budget."),
    ).toBeVisible();
    const recording = screen.getByRole("region", {
      name: "Recording and transcript",
    });
    expect(within(recording).getByText("No recording yet")).toBeVisible();
    expect(
      agenda.compareDocumentPosition(recording) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.queryByRole("region", { name: "What happened" }),
    ).not.toBeInTheDocument();
  });

  it("leads with what happened once the recording has a transcript and folds the agenda at the end", async () => {
    await renderPage(respondWith(HELD), WITH_TRANSCRIPTS);

    expect(timeline()).toEqual([
      "Done: Agenda found Sat, Jan 2, 2027",
      "Done: Revised, version 2 Wed, Jan 6, 2027",
      "Done: Meeting held Fri, Jan 8, 2027",
      "Done: Recording found Fri, Jan 8, 2027",
      "Latest: Transcript and summary Fri, Jan 8, 2027",
    ]);
    expect(
      screen.getByRole("link", { name: /Watch the recording/ }),
    ).toHaveAttribute("href", HELD.recordings[0]?.sourceUrl);
    expect(screen.getByText(AI_NOTE.agendaAndRecording)).toBeVisible();
    expect(screen.queryByText(/Written by AI/)).not.toBeInTheDocument();

    const happened = screen.getByRole("region", { name: "What happened" });
    const transcript = screen.getByRole("region", { name: "Transcript" });
    const agenda = screen.getByRole("region", { name: "Agenda" });
    expect(
      within(happened).getByText("The board approved the budget."),
    ).toBeVisible();
    expect(
      happened.compareDocumentPosition(transcript) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      transcript.compareDocumentPosition(agenda) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(within(agenda).getByText("Show agenda")).toBeInTheDocument();
    expect(
      within(agenda).getByText("The board will vote on the budget."),
    ).not.toBeVisible();
    expect(
      screen.queryByRole("region", { name: "Recording and transcript" }),
    ).not.toBeInTheDocument();
  });

  it("notes only the recording as AI material and drops the agenda when there is none", async () => {
    await renderPage(respondWith({ ...HELD, agenda: null }), WITH_TRANSCRIPTS);

    expect(screen.getByText(AI_NOTE.recording)).toBeVisible();
    expect(screen.getByRole("region", { name: "What happened" })).toBeVisible();
    expect(
      screen.queryByRole("region", { name: "Agenda" }),
    ).not.toBeInTheDocument();
  });

  it("keeps the agenda in full and leaves the recording out while transcripts are off", async () => {
    await renderPage(respondWith(HELD));

    expect(timeline()).toEqual([
      "Done: Agenda found Sat, Jan 2, 2027",
      "Done: Revised, version 2 Wed, Jan 6, 2027",
      "Latest: Meeting held Fri, Jan 8, 2027",
    ]);
    expect(
      screen.getByText("The board will vote on the budget."),
    ).toBeVisible();
    expect(screen.queryByText(/Watch the recording/)).not.toBeInTheDocument();
    expect(screen.queryByText("The board approved the budget.")).toBeNull();
    expect(screen.getByText(AI_NOTE.agenda)).toBeVisible();
  });

  it("has no AI note when the page shows nothing written by AI", async () => {
    await renderPage(
      respondWith({
        ...MEETING,
        agenda: { ...MEETING.agenda, summary: null },
      }),
    );

    expect(screen.queryByText(/made by AI/)).not.toBeInTheDocument();
  });

  it("adds an outline of the sections when transcripts are on", async () => {
    await renderPage(respondWith(MEETING), WITH_TRANSCRIPTS);

    const outlines = screen.getAllByRole("navigation", {
      name: "On this page",
    });
    expect(outlines).toHaveLength(2);
    for (const outline of outlines) {
      expect(
        within(outline)
          .getAllByRole("link")
          .map((link) => link.getAttribute("href"))
          .slice(0, 2),
      ).toEqual(["#agenda", "#transcript"]);
    }
    const agenda = screen.getByRole("region", { name: "Agenda" });
    expect(
      outlines.map((outline) => [
        outline.closest(".lg\\:hidden") !== null,
        outline.closest(".lg\\:block") !== null,
        outline.compareDocumentPosition(agenda) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ]),
    ).toEqual([
      [true, false, Node.DOCUMENT_POSITION_FOLLOWING],
      [false, true, 0],
    ]);
  });

  it.each([
    ["without audio", LONG],
    ["with audio", withAudio(LONG)],
    ["with several recordings", { ...LONG, recordings: TWICE_LONG }],
  ])("has only links to parts of the page %s", async (_case, meeting) => {
    HTMLMediaElement.prototype.pause = () => undefined;
    await renderPage(respondWith(meeting), WITH_AUDIO);

    const targets = screen
      .getAllByRole("link")
      .map((link) => link.getAttribute("href") ?? "")
      .filter((href) => href.startsWith("#") && href !== "#main");
    expect(targets).toContain("#transcript-1-2");
    expect(targets).toContain("#transcript-1-1000");
    expect(
      targets.filter(
        (target) =>
          document.querySelectorAll(`[id="${target.slice(1)}"]`).length !== 1,
      ),
    ).toEqual([]);
  });

  it("has no outline with only the agenda to show", async () => {
    await renderPage();

    expect(
      screen.queryByRole("navigation", { name: "On this page" }),
    ).not.toBeInTheDocument();
  });

  it("shows the no-agenda state when no agenda is published", async () => {
    await renderPage(respondWith({ ...MEETING, agenda: null }));

    expect(screen.getByText("No agenda yet")).toBeInTheDocument();
  });

  it("shows an alert when the API is unavailable", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    await renderPage(
      respondWith({ code: "internal_error", message: "boom" }, 500),
    );

    expect(screen.getByRole("alert")).toHaveTextContent(
      "This meeting is unavailable right now. Please try again later.",
    );
    expect(
      screen.getByRole("heading", { level: 1, name: "Meeting" }),
    ).toBeVisible();
    expect(screen.queryByRole("list", { name: "Timeline" })).toBeNull();
  });

  it("is not found when the API has no such meeting", async () => {
    const { default: MeetingPage, params } = await loadPage(
      ALL_FLAGS,
      respondWith({ code: "not_found", message: "not found" }, 404),
    );

    await expect(MeetingPage({ params })).rejects.toThrow("NEXT_NOT_FOUND");
  });

  it("is not found for a malformed id without a request", async () => {
    const { default: MeetingPage, fetchMock } = await loadPage(
      ALL_FLAGS,
      respondWith(MEETING),
    );

    await expect(
      MeetingPage({ params: Promise.resolve({ id: "not-a-uuid" }) }),
    ).rejects.toThrow("NEXT_NOT_FOUND");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("is not found when meeting pages are off", async () => {
    const {
      default: MeetingPage,
      params,
      fetchMock,
    } = await loadPage("agency-pages", respondWith(MEETING));

    await expect(MeetingPage({ params })).rejects.toThrow("NEXT_NOT_FOUND");
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("MeetingPage audio", () => {
  beforeEach(() => {
    freezeClock();
    HTMLMediaElement.prototype.pause = () => undefined;
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  async function markup(meeting: MeetingDetail, flags: string) {
    const { default: MeetingPage, params } = await loadPage(
      flags,
      respondWith(meeting),
    );
    return renderToStaticMarkup(await MeetingPage({ params }));
  }

  it("offers to listen first among the meeting's links", async () => {
    await renderPage(respondWith(withAudio(HELD)), WITH_AUDIO);

    const links = screen.getByRole("list", { name: "Links for this meeting" });
    const first = links.firstElementChild;
    expect(first).toContainElement(
      screen.getByRole("button", { name: "Listen" }),
    );
    expect(first).toHaveTextContent("0:04");
    expect(document.querySelector("audio")).toHaveAttribute(
      "src",
      "http://localhost:8080/v1/recordings/r1/audio",
    );
    expect(screen.getByText("Good morning.")).toHaveAttribute(
      "title",
      "Play from 0:00",
    );
    expect(screen.queryByRole("region", { name: "Audio player" })).toBeNull();
  });

  it("plays and marks the sentence that is clicked, in every block", async () => {
    await renderPage(respondWith(withAudio(LONG)), WITH_AUDIO);
    const element = document.querySelector("audio");
    if (element === null) {
      throw new Error("no audio element");
    }
    const player = fakeAudio(element);
    fireEvent.click(screen.getByRole("button", { name: "Listen" }));
    act(() => {
      player.loaded(1004);
    });
    const transcript = screen.getByRole("region", { name: "Transcript" });

    for (const [text, seconds] of [
      ["Item two.", 1000.5],
      ["Good morning.", 2],
      ["Item one.", 95],
      ["Call the roll.", 9],
    ] as const) {
      fireEvent.click(within(transcript).getByText(text));

      expect(element.currentTime).toBe(seconds);
      act(() => {
        player.reach(seconds);
      });
      expect(
        Array.from(
          transcript.querySelectorAll("[aria-current]"),
          (sentence) => sentence.textContent,
        ),
      ).toEqual([text]);
    }
    expect(within(transcript).getByText("Lost words.")).toBeVisible();
  });

  it.each([
    ["the audio flag is off", withAudio(HELD), HELD, WITH_TRANSCRIPTS],
    ["there is no stored audio", HELD, HELD, WITH_AUDIO],
    ["there are several recordings", withAudio(TWICE), TWICE, WITH_AUDIO],
    [
      "transcripts are off",
      withAudio(HELD),
      HELD,
      `${ALL_FLAGS},meeting-audio`,
    ],
  ])(
    "is the same page as before when %s",
    async (_case, meeting, plain, flags) => {
      const html = await markup(meeting, flags);

      expect(html).toBe(
        await markup(plain, flags.replace(",meeting-audio", "")),
      );
      expect(html).not.toMatch(/<audio|<button|data-sentence|Listen/);
    },
  );
});

describe("generateMetadata", () => {
  beforeEach(freezeClock);

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("names the meeting, agency and date", async () => {
    const { generateMetadata, params } = await loadPage(
      ALL_FLAGS,
      respondWith(MEETING),
    );

    expect(await generateMetadata({ params })).toEqual({
      title: "Regular Board Meeting — LA Metro",
      description:
        "Regular Board Meeting, a meeting of LA Metro on Wednesday, January 20, 2027.",
    });
  });

  it("describes a cancelled meeting as cancelled", async () => {
    const { generateMetadata, params } = await loadPage(
      ALL_FLAGS,
      respondWith({ ...MEETING, status: "cancelled" }),
    );

    expect(await generateMetadata({ params })).toMatchObject({
      description:
        "Regular Board Meeting, a meeting of LA Metro scheduled for Wednesday, January 20, 2027, has been cancelled.",
    });
  });

  it("says a scheduled meeting whose date has passed is unconfirmed", async () => {
    const { generateMetadata, params } = await loadPage(
      ALL_FLAGS,
      respondWith(PASSED),
    );

    expect(await generateMetadata({ params })).toMatchObject({
      description:
        "Regular Board Meeting, a meeting of LA Metro scheduled for Friday, January 15, 2027. The date has passed; Agendawire has no confirmation that it took place.",
    });
  });

  it("describes a past held meeting plainly", async () => {
    const { generateMetadata, params } = await loadPage(
      ALL_FLAGS,
      respondWith({ ...PASSED, status: "held" }),
    );

    expect(await generateMetadata({ params })).toMatchObject({
      description:
        "Regular Board Meeting, a meeting of LA Metro on Friday, January 15, 2027.",
    });
  });

  it("falls back to a plain title when the API is unavailable", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const { generateMetadata, params } = await loadPage(ALL_FLAGS, () =>
      Promise.reject(new TypeError("fetch failed")),
    );

    expect(await generateMetadata({ params })).toEqual({
      title: "Meeting",
    });
  });

  it("is not found when meeting pages are off", async () => {
    const { generateMetadata, params, fetchMock } = await loadPage(
      "",
      respondWith(MEETING),
    );

    await expect(generateMetadata({ params })).rejects.toThrow(
      "NEXT_NOT_FOUND",
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
