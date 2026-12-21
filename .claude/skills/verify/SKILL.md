---
name: verify
description: Prove a change to Agendawire works the way a visitor sees it, and produce the video, timeline and checks to attach to its pull request. Use before opening or updating a pull request that touches web/, api/, migrations or the seed, or when asked to verify, demo or record a feature. Picks the feature runbooks from the diff, runs each one's script, then explores its last part with Chrome DevTools MCP on the same recorded browser.
---

# Verify

This skill is a router. It holds the loop; each feature's steps live in `runbooks/<id>.md`, with its script beside it as `runbooks/<id>.mjs`, and you read a runbook only when it is selected. Run everything from the repo root with `V=.claude/skills/verify`.

Prerequisites: everything `verify-civic-scanner` needs (Go, Node 26, pnpm, `make install`, and Docker or a local Postgres), Playwright 1.61 or later resolvable from Node (`require("playwright")`, with Chromium installed), and ffmpeg.

## 1. Select

```bash
node $V/scripts/verify-select.mjs [--base origin/main]
```

It matches the changed files against each runbook's `covers:` globs. Run every `run` line. A `uncovered` line is a user-facing file no runbook covers: if the change adds or alters a feature there, write a runbook for it (see `runbooks/README.md`) before you verify, and say so in the pull request. Do not skip a selected runbook because the change looks small.

## 2. Launch

```bash
.claude/skills/verify-civic-scanner/scripts/civic-verify up            # prints RUN_ID, WEB_URL, EVIDENCE
.claude/skills/verify-civic-scanner/scripts/civic-verify doctor <run-id>
```

Never drive a run whose doctor fails. The stack itself is documented in `verify-civic-scanner`; read it only when something there fails.

## 3. Record and drive, per runbook

Use `OUT=$EVIDENCE/<runbook-id>`.

1. `node $V/scripts/verify-browser.mjs start "$OUT" --url "$WEB_URL"` starts one Chromium with a CDP endpoint on `127.0.0.1:9333`, an overlay that draws the cursor, a ripple on every click and a caption naming each action, and an action log. It records the whole session to `$OUT/video.webm`. One recorded browser at a time per port; pass `--port` to run another, and `--headed` to watch it locally.
2. `node $V/runbooks/<id>.mjs http://127.0.0.1:9333 "$WEB_URL" "$OUT"` runs the scripted part. It stops at the runbook's handoff state and writes `$OUT/script.json`. If it fails, the journey is broken: stop, report the failing check, do not explore.
3. Explore the rest with the Chrome DevTools MCP server (`chrome-devtools`, attached to the same browser through `.mcp.json` and `.cursor/mcp.json`). Follow the runbook's Explore section. First call `evaluate_script` with `() => window.__verifyOverlay.setSource("agent")` so captions say who acted. Before each action, narrate it: `evaluate_script` with `() => window.__verifyOverlay.note("Checking ...")`. Act with `take_snapshot` and `click`, `fill` or `press_key` by uid, never `click_at` coordinates. Call `hover` on the same uid before each `click`: the MCP click moves and presses in one instant, so without the hover the video shows the click before the cursor gets there. Check each pass criterion with `evaluate_script` or `take_snapshot`, and write the results to `$OUT/explore.md` as a table whose last column is `pass`, `fail` or `not run`, one row per criterion.
4. `node $V/scripts/verify-browser.mjs stop "$OUT"`, then `node $V/scripts/package-evidence.mjs "$OUT"` to write `video.mp4`, `preview.gif` and `timeline.md`.

If the `chrome-devtools` server is not loaded (MCP servers load when a session starts, once approved), do not switch to another browser tool: the Claude browser pane and Cursor's browser drive a different, unrecorded browser. Report the Explore criteria as not run, never as passed.

Chrome DevTools MCP keeps `emulate` settings only while it stays connected, and emulating a mobile viewport reloads the page; check the pass criterion after the reload.

Without Playwright, DevTools MCP can record on its own: `navigate_page` with `initScript` set to the contents of `$V/scripts/overlay.js`, then `screencast_start` with a `.mp4` `filePath`, the Explore steps, and `screencast_stop`. The video shows the same cursor, ripples and captions, but has no action log or timeline, and the overlay is lost on a full page load that `initScript` did not cover.

## 4. Confirm and report

For anything that reads or writes data, confirm it through a second, read-only view: `civic-verify fetch <run-id> api ...` or `civic-verify sql`. Then `civic-verify down <run-id>`; the evidence directory survives.

Publish the recordings once the pull request exists:

```bash
node $V/scripts/publish-evidence.mjs "$EVIDENCE" [--pr <number>] [--prefix <namespace>/] [--footer <markdown>]
```

It commits every runbook directory's `video.mp4`, `preview.gif`, `script.json`, `actions.jsonl` and Markdown files to `pr-assets/<number>`, a branch with no history in common with the code that is never merged, then posts or updates one evidence comment on the pull request with the GIF, links and pass counts. Run it again after a new run to update the same comment. A cleanup workflow deletes the branch when the pull request closes. `--prefix` puts the branch under a namespace your tool may push to, such as `claude/`; `--footer` appends the attribution your tool's rules require. It needs `gh` signed in with write access. Never commit recordings to the code branch: `make lint-evidence` fails on them.

In the pull request's `## Verification`, for each runbook: the scripted checks, each Explore criterion with pass or fail, a link to the evidence comment, and any `uncovered` files. Pull requests are public: record only seed data. A criterion you could not run is reported as not run, with the reason.

## Rules

- Inconclusive is not a pass, and a different path is not the same entry point.
- Never weaken a runbook to make it pass; a runbook that no longer matches the app is fixed in its own commit, with the reason.
- Kill only what you started: `verify-browser stop`, `civic-verify down`.
