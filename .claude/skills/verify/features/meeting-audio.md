---
covers:
  - web/src/app/meetings/[id]/_components/audio-*
  - web/src/app/meetings/[id]/_components/listen-button.tsx
  - web/src/app/meetings/[id]/_components/meeting-transcript.ts
  - web/src/app/meetings/[id]/_components/playable-transcript.tsx
  - web/src/app/meetings/[id]/_components/playback-position.ts
  - web/src/app/meetings/[id]/_components/player-*
  - web/src/app/meetings/[id]/_components/spoken-line.ts
  - web/src/components/ui/slider.tsx
  - api/internal/httpapi/recordings.go
script: meeting-audio.mjs
pages:
  - /meetings/22222222-2222-4222-8222-222222222222
---

# Meeting audio

A visitor can play a past meeting's recording on its page. "Listen" opens a player at the bottom of the page, with full controls on a phone. The sentence being spoken is highlighted, and choosing a time or a sentence plays from there. Nothing loads before "Listen", and playback stops when the visitor leaves the page.

## Sub-features

- `audio-listen` shows "Listen" in the meeting's links and opens the player.
- `audio-follow` highlights the spoken sentence and keeps it on screen until the visitor scrolls away.
- `audio-seek` jumps by time, sentence, skip button and slider.
- `audio-phone` shows a small bar with "Open player", which opens the full controls.
- `audio-close` closes the player and offers "Resume from" the same time.
- `audio-failure` says the audio could not be loaded, links to the recording and retries on "Play".

## How to get to it (user POV)

- Open a past meeting with a transcript from its agency page and choose "Listen".
- Choose a time or a sentence in the transcript.

## Driving it with civic-verify

Preconditions:

- The seed has no stored audio, so a baseline run shows no "Listen". After `up`:
  1. Start an `adobe/s3mock` container with an `audio` bucket.
  2. Make a 149 minute 45 second MP3 with the worker's settings: `-ac 1 -ar 16000 -c:a libmp3lame -b:a 32k -write_xing 0 -id3v2_version 0`. Without `-write_xing 0` Chromium jumps to the wrong place. Upload it to the bucket.
  3. Set `audio_key` and `audio_expires_at` on recording `5555…`.
  4. Restart the run's API on the same port with the `STORAGE_*` variables and `STORAGE_PATH_STYLE=true`. Stop the process that listens on the port: the recorded `API_PID` can be its wrapper, and the old API then keeps answering 404. Write the new pid to `API_PID` in the run's `state.env`.

- **Script.** `meeting-audio.mjs` drives every sub-feature except seeking by sentence.
- **Second view.** `GET /v1/recordings/55555555-5555-4555-8555-555555555555/audio` answers 302 to a signed link that serves `audio/mpeg`.

## Explore

**Goals**

- Seek by choosing a sentence, and by dragging the slider.
- Use the page's other controls ("On this page", "Show agenda") while the audio plays.
- Play to the end and start again.

**Vary**

- Keyboard only.
- Phone width, inside the full controls.
- Changing the speed, then closing and resuming.

**Rules**

- Exactly one sentence has `aria-current="true"` while the player is open, and none when it is closed.
- The time in the player matches the audio's `currentTime` to the second.
- "Listen", "Pause" and "Resume from" always match what the audio is doing.
- After "Close player", the keyboard focus is on the button in the meeting's links.

## Gotchas

- One turn of the mouse wheel is lost when it lands while the player is scrolling to the next sentence. Scroll in several small steps, as a visitor does.
- Headless Chromium plays the audio without a sound device. With a headed browser, mute it.
