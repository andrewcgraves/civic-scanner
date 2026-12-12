import { render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { MeetingDetail } from "@/lib/api/client";

const next = vi.hoisted(() => ({
  flagsOn: new Set<string>(),
  notFound: vi.fn(() => {
    throw new Error("NEXT_NOT_FOUND");
  }),
  transcriptSection: vi.fn<(props: { meeting: MeetingDetail }) => ReactNode>(
    () => <p>transcript section</p>,
  ),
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
vi.mock("./_components/transcript-section", () => ({
  TranscriptSection: next.transcriptSection,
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
    next.transcriptSection.mockClear();
  });

  it("shows the meeting header from the API", async () => {
    const fetchMock = await renderPage();

    expect(
      screen.getByRole("heading", { level: 1, name: "Regular Board Meeting" }),
    ).toBeVisible();
    expect(screen.getByText("Scheduled")).toHaveClass("before:bg-coral");
    expect(screen.queryByText("Date passed")).not.toBeInTheDocument();
    expect(
      screen.getByText("Wednesday, January 20, 2027 at 9:00 AM PST"),
    ).toHaveAttribute("dateTime", "2027-01-20T17:00:00Z");
    expect(
      screen.getByRole("link", {
        name: /View this meeting on LA Metro's site/,
      }),
    ).toHaveAttribute("href", MEETING.sourceUrl);
    expect(screen.queryByText(/has been cancelled/)).not.toBeInTheDocument();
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

    expect(screen.queryByText(/This meeting on/)).not.toBeInTheDocument();
  });

  it("leaves out the agency's meeting link when its address is not a web link", async () => {
    await renderPage(
      respondWith({ ...MEETING, sourceUrl: "data:text/html,<p>x</p>" }),
    );

    expect(screen.queryByText(/This meeting on/)).not.toBeInTheDocument();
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

    expect(screen.getByText("Postponed")).not.toHaveClass("line-through");
    expect(screen.queryByText(/has been cancelled/)).not.toBeInTheDocument();
  });

  it("shows a scheduled meeting whose date has passed as date passed, without calling it upcoming or held", async () => {
    await renderPage(respondWith(PASSED));

    expect(screen.getByText("Date passed")).not.toHaveClass("before:bg-coral");
    expect(screen.queryByText("Scheduled")).not.toBeInTheDocument();
    expect(screen.queryByText("Held")).not.toBeInTheDocument();
    expect(
      screen.getByText(
        "The date of this meeting has passed, and Civic Scanner has no confirmation from LA Metro's site that it took place.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/has been cancelled/)).not.toBeInTheDocument();
    expect(next.transcriptSection.mock.calls[0]?.[0]).toEqual({
      meeting: PASSED,
      display: "date-passed",
    });
  });

  it("keeps a scheduled meeting starting exactly now scheduled", async () => {
    await renderPage(respondWith({ ...MEETING, startsAt: NOW.toISOString() }));

    expect(screen.getByText("Scheduled")).toBeInTheDocument();
    expect(screen.queryByText(/date of this meeting has passed/)).toBeNull();
  });

  it.each([
    ["held", "Held", "bg-surface"],
    ["cancelled", "Cancelled", "line-through"],
  ] as const)(
    "keeps a past %s meeting's badge and does not say its date passed",
    async (status, label, mark) => {
      await renderPage(respondWith({ ...PASSED, status }));

      expect(screen.getByText(label)).toHaveClass(mark);
      expect(screen.queryByText("Date passed")).not.toBeInTheDocument();
      expect(screen.queryByText(/date of this meeting has passed/)).toBeNull();
      expect(next.transcriptSection.mock.calls[0]?.[0]).toMatchObject({
        display: status,
      });
    },
  );

  it("says prominently that a cancelled meeting is cancelled", async () => {
    await renderPage(respondWith({ ...MEETING, status: "cancelled" }));

    expect(screen.getByText("Cancelled")).toBeInTheDocument();
    expect(
      screen.getByText("This meeting has been cancelled"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/LA Metro lists this meeting as cancelled/),
    ).toBeInTheDocument();
  });

  it("renders the agenda section and then the transcript section with the meeting", async () => {
    await renderPage();

    const agenda = screen.getByRole("region", { name: "Agenda" });
    expect(
      within(agenda).getByText("The board will vote on the budget."),
    ).toBeInTheDocument();
    expect(next.transcriptSection).toHaveBeenCalledTimes(1);
    expect(next.transcriptSection.mock.calls[0]?.[0]).toEqual({
      meeting: MEETING,
      display: "scheduled",
    });
    const transcript = screen.getByText("transcript section");
    expect(
      agenda.compareDocumentPosition(transcript) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("adds an outline of the sections when transcripts are on", async () => {
    await renderPage(respondWith(MEETING), `${ALL_FLAGS},meeting-transcripts`);

    const outlines = screen.getAllByRole("navigation", {
      name: "On this page",
    });
    expect(outlines).toHaveLength(2);
    for (const outline of outlines) {
      expect(
        within(outline)
          .getAllByRole("link")
          .map((link) => link.getAttribute("href"))
          .slice(0, 3),
      ).toEqual(["#agenda", "#agenda-summary", "#transcript"]);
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
    expect(next.transcriptSection).not.toHaveBeenCalled();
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
        "Regular Board Meeting, a meeting of LA Metro scheduled for Friday, January 15, 2027. The date has passed; Civic Scanner has no confirmation that it took place.",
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
