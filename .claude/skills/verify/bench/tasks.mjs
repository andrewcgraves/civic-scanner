const MEETING = "/meetings/22222222-2222-4222-8222-222222222222";
const isPhone = (s) => s.width <= 480;
const isDesktop = (s) => s.width >= 1024;
const onHome = (s) => s.path === "/";
const onMeeting = (s) => s.path === MEETING;

export const TASKS = {
  "agency-list": {
    ask: "Show me the home page agency carousel and the agency list working.",
    beats: [
      ["home page with the carousel at its start", (s) => onHome(s) && isDesktop(s) && s.atStart],
      ["paging the carousel forward to the last agency", (s) => onHome(s) && isDesktop(s) && s.atEnd],
      ["paging back to the first agency", (s, before) => onHome(s) && isDesktop(s) && s.atStart && before.some((b) => onHome(b) && b.atEnd)],
      ["pausing the automatic scroll and starting it again", (s, before) => onHome(s) && s.playing === true && before.some((b) => onHome(b) && b.playing === false)],
      ["the /agencies list with its seven Coming soon badges", (s) => s.path === "/agencies" && s.comingSoon === 7],
      ["opening Metrolink from that list", (s, before) => s.path === "/agencies/metrolink" && before.at(-1)?.path === "/agencies"],
      ["the carousel on a phone (390 px), paged to its end", (s) => onHome(s) && isPhone(s) && s.atEnd],
    ],
  },
  "meeting-page": {
    ask: 'Show me the "On this page" outline of a meeting working.',
    beats: [
      ["going from the home page to LA Metro to its past meeting", (s, before) => onMeeting(s) && before.some(onHome) && before.some((b) => b.path === "/agencies/la-metro")],
      ["the outline rail at desktop width", (s) => onMeeting(s) && isDesktop(s) && s.rail],
      ["jumping to Transcript from the rail", (s) => onMeeting(s) && isDesktop(s) && s.hash === "#recording-1-transcript"],
      ["jumping to 1:00:00 from the rail", (s) => onMeeting(s) && isDesktop(s) && s.hash === "#transcript-1-3600"],
      ["Back to top", (s) => onMeeting(s) && isDesktop(s) && s.hash === "#main" && s.scrollY < 100],
      ["the closed disclosure on a phone (390 px)", (s) => onMeeting(s) && isPhone(s) && s.disclosure === false],
      ["opening the disclosure", (s) => onMeeting(s) && isPhone(s) && s.disclosure === true],
      ["jumping to What happened from the disclosure", (s) => onMeeting(s) && isPhone(s) && s.hash === "#what-happened"],
    ],
  },
};

export function observePage() {
  const visible = (element) => Boolean(element?.checkVisibility());
  const track = document.querySelector('ul[aria-label="Agencies"]');
  const playback = document.querySelector('button[aria-label="Pause scrolling"], button[aria-label="Start scrolling"]');
  const summary = [...document.querySelectorAll("summary")].find((element) => element.innerText.trim() === "On this page");
  return {
    path: location.pathname,
    hash: location.hash,
    width: document.documentElement.clientWidth,
    scrollY: Math.round(scrollY),
    atStart: track ? track.scrollLeft <= 4 : null,
    atEnd: track ? track.scrollWidth > track.clientWidth + 8 && track.scrollLeft + track.clientWidth >= track.scrollWidth - 4 : null,
    playing: playback ? playback.getAttribute("aria-label") === "Pause scrolling" : null,
    comingSoon: [...document.querySelectorAll("li")].filter((element) => element.innerText.includes("Coming soon")).length,
    rail: [...document.querySelectorAll('nav[aria-label="On this page"]')].some((element) => visible(element) && !element.closest("details")),
    disclosure: visible(summary) ? summary.parentElement.open : null,
  };
}

export function beatsShown(task, states) {
  return TASKS[task].beats.map(([name, holds]) => ({
    name,
    shown: states.some((state, index) => holds(state, states.slice(0, index))),
  }));
}
