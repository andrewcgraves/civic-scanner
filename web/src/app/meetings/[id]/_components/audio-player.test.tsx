import {
  act,
  createEvent,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { Profiler } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Recording } from "@/lib/api/client";
import { fakeAudio } from "@/test-support/audio";

import { AudioPlayer } from "./audio-player";
import { ListenButton } from "./listen-button";
import { meetingTranscript } from "./meeting-transcript";
import { WhatHappened } from "./transcript-section";

const TRANSCRIPT = {
  summary: "The board approved item one.",
  segments: [
    { startMs: 1000, endMs: 4000, text: "Good morning." },
    { startMs: 5000, endMs: 9000, text: "Please call the roll." },
    { startMs: 401_000, endMs: 412_000, text: "Questions? Motion maybe." },
    { startMs: 412_000, endMs: 424_000, text: "Go ahead." },
    { startMs: 424_000, endMs: 6_112_000, text: "I will make it again." },
  ],
};

const RECORDING: Recording = {
  sourceUrl: "https://metro.granicus.com/player/clip/1",
  transcript: TRANSCRIPT,
  audioPath: "/recordings/r1/audio",
};

const VIEWPORT = 1000;
const DOCK_TOP = 936;
const LINE_GAP = 1000;
const FIRST_LINE_TOP = 2000;

const scrollTo = vi.fn();

function rectangle(top: number, bottom: number) {
  return { top, bottom } as DOMRect;
}

function stubLayout() {
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
    function (this: Element) {
      if (this.hasAttribute("data-audio-dock")) {
        return rectangle(DOCK_TOP, VIEWPORT);
      }
      const offset = (top: number) => top - window.scrollY;
      if (this.tagName === "SECTION") {
        return rectangle(offset(FIRST_LINE_TOP - 100), offset(9000));
      }
      const top =
        FIRST_LINE_TOP + Number(this.getAttribute("data-sentence")) * LINE_GAP;
      return rectangle(offset(top), offset(top + 28));
    },
  );
}

function scrollPage(top: number) {
  act(() => {
    vi.stubGlobal("scrollY", top);
    window.dispatchEvent(new Event("scroll"));
  });
}

function audioElement(container: HTMLElement): HTMLAudioElement {
  const element = container.querySelector("audio");
  if (element === null) {
    throw new Error("no audio element");
  }
  return element;
}

function playableTranscript(recording: Recording) {
  const transcript = meetingTranscript(
    { recordings: [recording] },
    { transcriptsOn: true, audioOn: true },
  );
  if (transcript === null || transcript.audio === null) {
    throw new Error("needs a playable recording");
  }
  return { transcript, audio: transcript.audio };
}

function renderPlayer(recording = RECORDING) {
  const { transcript, audio } = playableTranscript(recording);
  const view = render(
    <AudioPlayer
      audio={audio}
      agencyName="Metrolink"
      title="Board of Directors"
    >
      <ListenButton />
      <a href="#summary">Summary</a>
      <WhatHappened transcript={transcript} />
    </AudioPlayer>,
  );
  const player = fakeAudio(audioElement(view.container));
  return {
    ...view,
    ...player,
    loaded: () => {
      act(() => {
        player.loaded(6112);
      });
    },
    reach: (seconds: number) => {
      act(() => {
        player.reach(seconds);
      });
    },
    stall: () => {
      act(() => {
        player.stall();
      });
    },
    fail: () => {
      act(() => {
        player.fail();
      });
    },
    finish: () => {
      act(() => {
        player.finish();
      });
    },
  };
}

function dock() {
  return screen.getByRole("region", { name: "Audio player" });
}

function inDock(name: string | RegExp) {
  return within(dock()).getByRole("button", { name });
}

function listen(name: string | RegExp) {
  const [button] = screen.getAllByRole("button", { name });
  if (button === undefined) {
    throw new Error("no listen button");
  }
  return button;
}

function sentence(text: string) {
  return screen.getByText(text, { selector: "span[data-sentence]" });
}

function sheet() {
  return screen.getByRole<HTMLDialogElement>("dialog", { hidden: true });
}

function spoken(container: HTMLElement) {
  return Array.from(
    container.querySelectorAll('[aria-current="true"]'),
    (line) => line.textContent,
  );
}

function play() {
  const player = renderPlayer();
  fireEvent.click(listen("Listen"));
  player.loaded();
  return player;
}

beforeEach(() => {
  stubLayout();
  vi.stubGlobal("scrollTo", scrollTo);
  vi.stubGlobal("scrollY", 0);
  vi.stubGlobal("innerHeight", VIEWPORT);
  HTMLDialogElement.prototype.showModal = function showModal() {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function close() {
    this.open = false;
  };
});

afterEach(() => {
  scrollTo.mockReset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.getSelection()?.removeAllRanges();
  window.history.replaceState(null, "", "/");
});

describe("before the first play", () => {
  it("plays nothing, downloads nothing and shows no dock", () => {
    const { container, element, play: start } = renderPlayer();

    expect(element).toHaveAttribute("preload", "none");
    expect(element).toHaveAttribute(
      "src",
      "http://localhost:8080/v1/recordings/r1/audio",
    );
    expect(element).not.toHaveAttribute("autoplay");
    expect(start).not.toHaveBeenCalled();
    expect(screen.queryByRole("region", { name: "Audio player" })).toBeNull();
    expect(container.querySelector("[data-audio-dock]")).toBeNull();
    expect(spoken(container)).toEqual([]);
  });

  it("offers Listen with the length of the recording", () => {
    renderPlayer();

    expect(listen("Listen")).toBeVisible();
    expect(screen.getByText("1:41:52")).toHaveAttribute(
      "dateTime",
      "PT1H41M52S",
    );
  });
});

describe("the Listen button", () => {
  it("opens the dock, does not follow, and becomes Pause", () => {
    play();

    expect(listen("Pause")).toHaveTextContent("Pause");
    expect(dock()).toHaveTextContent("0:00 of 1:41:52");
    expect(scrollTo).not.toHaveBeenCalled();
  });

  it("offers to resume from where it was paused", () => {
    const { reach, element, play: start } = play();
    reach(401.4);

    fireEvent.click(listen("Pause"));
    expect(element.paused).toBe(true);
    fireEvent.click(listen("Resume from 6:41"));

    expect(start).toHaveBeenCalledTimes(2);
    expect(element.currentTime).toBe(401.4);
  });

  it("says Listen again at the end", () => {
    const { finish } = play();

    finish();

    expect(listen("Listen")).toBeVisible();
    expect(dock()).toBeVisible();
  });
});

describe("the transcript", () => {
  it("marks the spoken sentence and mutes the later ones of its minute", () => {
    const { container, reach } = play();

    reach(413);

    expect(spoken(container)).toEqual(["Go ahead."]);
    expect(sentence("I will make it again.")).toHaveClass("text-ink-muted");
    expect(sentence("Questions? Motion maybe.")).not.toHaveClass(
      "text-ink-muted",
    );
    expect(sentence("Good morning.")).not.toHaveClass("text-ink-muted");
    expect(container.querySelector("#transcript-1-401")).toHaveClass("isolate");
    expect(container.querySelector("#transcript-1-1")).not.toHaveClass(
      "isolate",
    );
  });

  it("plays from a clicked sentence and follows", () => {
    const { element, loaded } = renderPlayer();

    fireEvent.click(sentence("Go ahead."));
    loaded();

    expect(element.currentTime).toBe(412);
    expect(element.paused).toBe(false);
    expect(scrollTo).toHaveBeenLastCalledWith({
      top: FIRST_LINE_TOP + 3 * LINE_GAP - 320,
      behavior: "smooth",
    });
    expect(sentence("Go ahead.")).toHaveAttribute("title", "Play from 6:52");
  });

  it("leaves a click alone while text is selected", () => {
    const { play: start } = renderPlayer();
    const line = sentence("Go ahead.");
    window.getSelection()?.selectAllChildren(line);

    fireEvent.click(line);

    expect(start).not.toHaveBeenCalled();
  });

  it("ignores a click beside the sentences", () => {
    const { container, play: start } = renderPlayer();
    const block = container.querySelector("#transcript-1-1");

    fireEvent.click(block as HTMLElement);

    expect(start).not.toHaveBeenCalled();
  });

  it("plays from a minute's time and puts it in the address without a jump", () => {
    const { element, loaded } = renderPlayer();
    const time = screen.getByRole("link", { name: /^Play from\s*6:41$/ });
    expect(time).toHaveAttribute("href", "#transcript-1-401");
    const click = createEvent.click(time);

    fireEvent(time, click);
    loaded();

    expect(click.defaultPrevented).toBe(true);
    expect(window.location.hash).toBe("#transcript-1-401");
    expect(element.currentTime).toBe(401);
    expect(scrollTo).toHaveBeenCalled();
  });

  it.each(["metaKey", "ctrlKey", "shiftKey", "altKey"])(
    "leaves a minute's time a plain link with the %s",
    (modifier) => {
      const { play: start } = renderPlayer();
      const time = screen.getByRole("link", { name: /^Play from\s*6:41$/ });
      const click = createEvent.click(time, { [modifier]: true });

      fireEvent(time, click);

      expect(click.defaultPrevented).toBe(false);
      expect(start).not.toHaveBeenCalled();
    },
  );

  it("does not render the transcript again while the same sentence goes on", () => {
    const { transcript, audio } = playableTranscript(RECORDING);
    const onRender = vi.fn();
    const { container } = render(
      <AudioPlayer audio={audio} agencyName="Metrolink" title="Board">
        <ListenButton />
        <Profiler id="transcript" onRender={onRender}>
          <WhatHappened transcript={transcript} />
        </Profiler>
      </AudioPlayer>,
    );
    const player = fakeAudio(audioElement(container));
    fireEvent.click(listen("Listen"));
    act(() => {
      player.loaded(6112);
      player.reach(413);
    });
    onRender.mockClear();

    act(() => {
      player.reach(414);
    });
    act(() => {
      player.reach(415);
    });
    expect(onRender).not.toHaveBeenCalled();

    act(() => {
      player.reach(424);
    });
    expect(onRender).toHaveBeenCalledTimes(1);
  });
});

describe("the dock", () => {
  it("shows the time and the spoken sentence", () => {
    const { reach } = play();

    reach(401.4);

    expect(dock()).toHaveTextContent("6:41 of 1:41:52");
    expect(within(dock()).getByText("Questions? Motion maybe.")).toBeVisible();
  });

  it("shows the first sentence muted until someone speaks", () => {
    const { reach } = play();
    const line = within(dock()).getByText("Good morning.");
    expect(line).toHaveClass("text-ink-muted");

    reach(1);

    expect(line).not.toHaveClass("text-ink-muted");
  });

  it("pauses, plays and skips fifteen seconds each way", () => {
    const { reach, element } = play();
    reach(401);

    fireEvent.click(inDock("Back 15 seconds"));
    expect(element.currentTime).toBe(386);
    fireEvent.click(inDock("Forward 15 seconds"));
    expect(element.currentTime).toBe(401);
    fireEvent.click(inDock("Pause"));
    expect(element.paused).toBe(true);
    fireEvent.click(inDock("Play"));
    expect(element.paused).toBe(false);
  });

  it("seeks with a slider that says the time in words", () => {
    const { element } = play();
    const slider = within(dock()).getByRole("slider", {
      name: "Position in the meeting",
    });

    fireEvent.change(slider, { target: { value: "401" } });

    expect(element.currentTime).toBe(401);
    expect(slider).toHaveValue("401");
    expect(slider).toHaveAttribute("max", "6112");
    expect(slider).toHaveAttribute("aria-valuetext", "6 minutes 41 seconds");
  });

  it("changes the speed", () => {
    const { element } = play();

    fireEvent.click(inDock("Speed 1 times"));

    expect(element.playbackRate).toBe(1.5);
    expect(inDock("Speed 1.5 times")).toHaveTextContent("1.5x");
  });

  it("says it is loading until the audio plays", () => {
    const { loaded } = renderPlayer();
    fireEvent.click(listen("Listen"));

    expect(dock()).toHaveAttribute("aria-busy", "true");
    expect(within(dock()).getByText("Loading audio…")).toBeVisible();
    expect(listen("Pause")).toBeVisible();

    loaded();

    expect(dock()).toHaveAttribute("aria-busy", "false");
    expect(within(dock()).queryByText("Loading audio…")).toBeNull();
  });

  it("reports a failure with a way to the agency's recording, and retries in place", () => {
    const { reach, fail, load, loaded, element } = play();
    reach(401);

    fail();

    expect(within(dock()).getByRole("alert")).toHaveTextContent(
      "The audio could not be loaded.",
    );
    expect(
      within(dock()).getByRole("link", { name: /Watch the recording/ }),
    ).toHaveAttribute("href", RECORDING.sourceUrl);

    fireEvent.click(inDock("Play"));
    loaded();

    expect(load).toHaveBeenCalledTimes(1);
    expect(element.currentTime).toBe(401);
    expect(within(dock()).queryByRole("alert")).toBeNull();
  });

  it("has no link in a failure when the recording's address is not a web link", () => {
    const { fail } = renderPlayer({ ...RECORDING, sourceUrl: "file:///clip" });
    fireEvent.click(listen("Listen"));

    fail();

    expect(within(dock()).getByRole("alert")).toBeVisible();
    expect(within(dock()).queryByRole("link")).toBeNull();
  });

  it("closes by pausing, and hands the focus to a button that resumes", () => {
    const { container, reach, element } = play();
    reach(401);
    const focus = vi.spyOn(HTMLElement.prototype, "focus");

    fireEvent.click(inDock("Close player"));

    expect(element.paused).toBe(true);
    expect(screen.queryByRole("region", { name: "Audio player" })).toBeNull();
    expect(spoken(container)).toEqual([]);
    expect(listen("Resume from 6:41")).toHaveFocus();
    expect(focus).toHaveBeenLastCalledWith({ preventScroll: true });
  });

  it("pauses when the visitor leaves the page", () => {
    const { unmount, element } = play();

    unmount();

    expect(element.paused).toBe(true);
  });
});

describe("following", () => {
  it("offers the way back to a line further down or up, naming the transcript from elsewhere", () => {
    const { reach } = play();
    reach(401);
    expect(inDock("Back to 6:41 in the transcript")).toBeVisible();

    scrollPage(5000);
    expect(inDock("Back to 6:41")).toBeVisible();

    scrollPage(3500);
    expect(inDock("Follow along")).toBeVisible();
  });

  it("scrolls to the line and to each new sentence once it is on", () => {
    const { reach } = play();
    reach(401);

    fireEvent.click(inDock(/^Back to/));
    expect(scrollTo).toHaveBeenLastCalledWith({
      top: FIRST_LINE_TOP + 2 * LINE_GAP - 320,
      behavior: "smooth",
    });
    scrollPage(3680);
    expect(inDock("Following")).toBeVisible();

    scrollTo.mockClear();
    reach(402);
    expect(scrollTo).not.toHaveBeenCalled();
    reach(412);
    expect(scrollTo).toHaveBeenCalledTimes(1);
  });

  it("does not animate for a visitor who prefers reduced motion", () => {
    window.matchMedia = vi.fn(() =>
      Object.assign(new EventTarget(), { matches: true }),
    ) as unknown as typeof window.matchMedia;
    play();

    fireEvent.click(inDock(/^Back to/));

    expect(scrollTo).toHaveBeenLastCalledWith(
      expect.objectContaining({ behavior: "auto" }),
    );
  });

  function follow() {
    const player = play();
    player.reach(401);
    scrollPage(3680);
    fireEvent.click(inDock("Follow along"));
    expect(inDock("Following")).toBeVisible();
    return player;
  }

  it.each([
    ["the wheel", () => fireEvent.wheel(document.body)],
    ["a touch", () => fireEvent.touchMove(document.body)],
    ["Page Down", () => fireEvent.keyDown(document.body, { key: "PageDown" })],
    ["the space bar", () => fireEvent.keyDown(document.body, { key: " " })],
    ["a link on the page", () => fireEvent.click(screen.getByText("Summary"))],
  ])("stops with %s", (_name, scroll) => {
    follow();

    scroll();

    expect(inDock("Follow along")).toBeVisible();
  });

  it.each([
    [
      "an arrow key on the slider",
      () => fireEvent.keyDown(screen.getByRole("slider"), { key: "ArrowUp" }),
    ],
    [
      "a touch on the slider",
      () => fireEvent.touchMove(screen.getByRole("slider")),
    ],
    [
      "the space bar on a button",
      () => fireEvent.keyDown(inDock("Pause"), { key: " " }),
    ],
    ["another key", () => fireEvent.keyDown(document.body, { key: "a" })],
    ["a click elsewhere", () => fireEvent.click(document.body)],
  ])("goes on after %s", (_name, act) => {
    follow();

    act();

    expect(inDock("Following")).toBeVisible();
  });
});

describe("the sheet", () => {
  function open() {
    const player = play();
    player.reach(401);
    fireEvent.click(inDock("Open player"));
    expect(sheet().open).toBe(true);
    return player;
  }

  function inSheet(name: string | RegExp) {
    return within(sheet()).getByRole("button", { name });
  }

  it("has the meeting, the sentence and every control", () => {
    open();

    expect(sheet()).toHaveAccessibleName("Audio player");
    expect(sheet()).toHaveTextContent("Metrolink · Board of Directors");
    expect(sheet()).toHaveTextContent("Questions? Motion maybe.");
    expect(within(sheet()).getByRole("slider")).toHaveValue("401");
    for (const name of [
      "Speed 1 times",
      "Back 15 seconds",
      "Pause",
      "Forward 15 seconds",
      "Close player",
    ]) {
      expect(inSheet(name)).toBeVisible();
    }
  });

  it("closes from its handle and its backdrop, but not from its content", () => {
    open();
    fireEvent.click(within(sheet()).getByText(/^Metrolink/));
    expect(sheet().open).toBe(true);

    fireEvent.click(inSheet("Close full controls"));
    expect(sheet().open).toBe(false);

    fireEvent.click(inDock("Open player"));
    fireEvent.click(sheet());
    expect(sheet().open).toBe(false);
  });

  it("closes itself before scrolling back to the line", () => {
    open();

    fireEvent.click(inSheet(/^Back to/));

    expect(sheet().open).toBe(false);
    expect(scrollTo).toHaveBeenCalled();
  });

  it("closes the player and hands over the focus", () => {
    open();

    fireEvent.click(inSheet("Close player"));

    expect(screen.queryByRole("dialog", { hidden: true })).toBeNull();
    expect(listen("Resume from 6:41")).toHaveFocus();
  });

  it("shows loading and failure too", () => {
    const { stall, fail } = open();

    stall();
    expect(within(sheet()).getByText("Loading audio…")).toBeVisible();

    fail();

    expect(within(sheet()).getByRole("alert")).toBeVisible();
  });
});

describe("audio controls without a player", () => {
  it("say what is missing", () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);

    expect(() => render(<ListenButton />)).toThrow(
      "Audio controls need an AudioPlayer around them.",
    );
  });
});
