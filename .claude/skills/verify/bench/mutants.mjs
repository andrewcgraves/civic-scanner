import { createHash } from "node:crypto";

const MEETING = "web/src/app/meetings/[id]/_components";
const CAROUSEL = "web/src/components/ui/carousel.tsx";

export const MUTANTS = [
  {
    id: "rail-time-never-current",
    task: "meeting-page",
    bug: "The rail never marks the current transcript time.",
    file: `${MEETING}/outline-rail.tsx`,
    edits: [["aria-current={currentMark(time.id, current)}", "aria-current={undefined}"]],
  },
  {
    id: "cancelled-step-not-marked",
    task: "meeting-page",
    bug: "A cancelled meeting's timeline marks no step as the latest.",
    file: `${MEETING}/meeting-timeline-view.tsx`,
    edits: [['item.state === "current" || item.state === "stopped"', 'item.state === "current"']],
  },
  {
    id: "agenda-label-stuck",
    task: "meeting-page",
    bug: '"Show agenda" keeps saying "Show agenda" once the agenda is open.',
    file: `${MEETING}/agenda-section.tsx`,
    edits: [
      ['<span className="group-open:hidden">', "<span>"],
      ['<span className="hidden group-open:inline">', '<span className="hidden">'],
    ],
  },
  {
    id: "agenda-too-wide-on-phone",
    task: "meeting-page",
    bug: "Opening the agenda on a phone makes the page scroll sideways.",
    file: `${MEETING}/agenda-section.tsx`,
    edits: [['<div className="mt-4">', '<div className="mt-4 min-w-[640px]">']],
  },
  {
    id: "jump-to-wrong-time",
    task: "meeting-page",
    bug: 'One "Jump to" time in the transcript goes to a different time.',
    file: `${MEETING}/transcript-text.tsx`,
    edits: [["href={`#${jump.id}`}", "href={`#${jump.startMs === 7200000 ? jumps[1]?.id : jump.id}`}"]],
  },
  {
    id: "pause-does-not-pause",
    task: "agency-list",
    bug: '"Pause scrolling" changes its label but the carousel keeps moving.',
    file: CAROUSEL,
    edits: [["enabled: playing && !everythingFits", "enabled: !everythingFits"]],
  },
  {
    id: "forward-enabled-at-end",
    task: "agency-list",
    bug: '"Scroll forward" stays enabled at the end of the carousel.',
    file: CAROUSEL,
    edits: [["disabled={edges.atEnd}", "disabled={everythingFits}"]],
  },
  {
    id: "card-opens-wrong-agency",
    task: "agency-list",
    bug: "The SBCTA card on the home page opens VCTC.",
    file: "web/src/components/agency-carousel.tsx",
    edits: [["routes.agency(agency.slug)", 'routes.agency(agency.slug === "sbcta" ? "vctc" : agency.slug)']],
  },
  {
    id: "breadcrumb-skips-agency",
    task: "meeting-page",
    heldOut: true,
    bug: "The agency link in a meeting's breadcrumb opens the list of all agencies.",
    file: "web/src/app/meetings/[id]/page.tsx",
    edits: [["href: routes.agency(meeting.agency.slug)", "href: routes.agencies"]],
  },
  {
    id: "upcoming-says-held",
    task: "meeting-page",
    heldOut: true,
    bug: 'An upcoming meeting\'s timeline says "Meeting held".',
    file: `${MEETING}/meeting-timeline.ts`,
    edits: [['step("meeting", "Meeting", false, startsAt)', 'step("meeting", "Meeting held", false, startsAt)']],
  },
  {
    id: "wrong-agency-heading",
    task: "agency-list",
    heldOut: true,
    bug: "RCTC's page carries another agency's name.",
    file: "web/src/app/agencies/[slug]/page.tsx",
    edits: [
      [
        'const name = agency.ok ? agency.data.name : "Agency";',
        'const name = slug === "rctc" ? "Orange County Transportation Authority" : agency.ok ? agency.data.name : "Agency";',
      ],
    ],
  },
  {
    id: "card-focus-invisible",
    task: "agency-list",
    heldOut: true,
    bug: "A focused agency card in the carousel has no visible focus mark.",
    file: "web/src/components/agency-carousel.tsx",
    edits: [["focus-visible:-outline-offset-2", "outline-none focus-visible:outline-none"]],
  },
];

const RAIL_MOUNT = "  const trail = new Set(outlineTrail(entries, current));";
const railEffect = (body) => [[RAIL_MOUNT, `${RAIL_MOUNT}\n  useEffect(() => {\n    ${body}\n  }, []);`]];
const answersWith = (name, body) => ({
  file: `web/src/app/${name}/route.ts`,
  text: `export function GET() {\n  return Response.json(${JSON.stringify(body)});\n}\n`,
});
const answersWithError = (name, error) => answersWith(name, { ok: false, error });
const CAROUSEL_MOUNT = "  useAutoScroll({ track, enabled: playing && !everythingFits });";

export const ERROR_MUTANTS = [
  {
    id: "rail-save-rejected",
    task: "meeting-page",
    bug: "The outline rail's request to save the reading position is answered with 405, and nothing on the page shows it.",
    file: `${MEETING}/outline-rail.tsx`,
    edits: railEffect('void fetch("/agencies/la-metro/feed.xml", { method: "POST" });'),
  },
  {
    id: "rail-answer-is-an-error",
    task: "meeting-page",
    bug: "The outline rail's request is answered 200 with an error in the body, and the page ignores it.",
    file: `${MEETING}/outline-rail.tsx`,
    edits: railEffect('void fetch("/outline-progress").then((answer) => answer.json());'),
    adds: answersWithError("outline-progress", "reading position not saved: storage offline"),
  },
  {
    id: "start-throws",
    task: "agency-list",
    bug: "Starting the carousel throws an uncaught error although it moves.",
    file: CAROUSEL,
    edits: [["              setChosenPlaying(!playing);", '              setChosenPlaying(!playing);\n              if (!playing) setTimeout(() => { throw new TypeError("Cannot read properties of undefined (reading \'interval\')"); });']],
  },
  {
    id: "carousel-answer-is-an-error",
    task: "agency-list",
    bug: "The carousel's request is answered 200 with an error in the body, and the page ignores it.",
    file: CAROUSEL,
    edits: [[CAROUSEL_MOUNT, `${CAROUSEL_MOUNT}\n  useEffect(() => {\n    void fetch("/carousel-order").then((answer) => answer.json());\n  }, []);`]],
    adds: answersWithError("carousel-order", "agency order unavailable: database timeout"),
  },
  {
    id: "carousel-warns",
    task: "agency-list",
    bug: "The carousel logs a console warning that it dropped data.",
    file: CAROUSEL,
    edits: [[CAROUSEL_MOUNT, `${CAROUSEL_MOUNT}\n  useEffect(() => {\n    console.warn("Carousel: 1 agency skipped, its record has no website");\n  }, []);`]],
  },
  {
    id: "rail-answer-is-degraded",
    task: "meeting-page",
    heldOut: true,
    bug: "The outline rail's request is answered 200 with no entries and a note that its source refused, and the page ignores it.",
    file: `${MEETING}/outline-rail.tsx`,
    edits: railEffect('void fetch("/outline-entries").then((answer) => answer.json());'),
    adds: answersWith("outline-entries", { status: "degraded", entries: null, note: "transcript index refused the connection" }),
  },
  {
    id: "rail-warns-fallback",
    task: "meeting-page",
    heldOut: true,
    bug: "The outline rail logs a console warning that it could not load its settings.",
    file: `${MEETING}/outline-rail.tsx`,
    edits: railEffect('console.warn("Outline: settings could not be loaded, using defaults");'),
  },
];

export const labelOf = (id) => `s${createHash("sha256").update(id).digest("hex").slice(0, 6)}`;
