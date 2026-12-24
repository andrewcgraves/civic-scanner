---
name: verify
description: Prove a change to Agendawire works the way a visitor sees it, on the real stack (Go API and Next.js web on a disposable Postgres), and produce the checks, screenshots and optional video for its pull request. Use before opening or updating a pull request that touches web/, api/, migrations or the seed, or when asked to verify, demo, record or drive the site end to end. Picks the features to run from the diff, runs each feature's script, proves it against the base branch, has you look at the screenshots, then has you explore each feature on a recorded browser through the chrome-devtools MCP server.
---

# Verify

This file holds the loop. Each feature's recipe lives in `features/<id>.md`, with its script beside it as `<id>.mjs` when it has one, and you read a feature file only when it is selected. `stack.md` documents the stack, driving a feature by hand and the proof standards; read it when a step below sends you there. Run everything from the repo root with `V=.claude/skills/verify`. `civic-verify` below means `$V/scripts/civic-verify`.

To verify ingestion or the worker's commands, use the `verify-civic-worker` skill.

Prerequisites: Go, Node 26, pnpm, `make install` done in this checkout, Docker or a local Postgres, and Playwright 1.61 or later resolvable from Node (`require("playwright")`, with Chromium installed). Packaging a video also needs ffmpeg.

## 1. Select

```bash
node $V/scripts/verify-select.mjs [--base origin/main]
```

It matches the changed files against each feature's `covers:` globs and prints one line per result:

- `run <id> <script>`: run that script (step 3).
- `read <id> <recipe>`: the feature has no script. Drive it by hand from its recipe, as Drive in `stack.md` describes.
- `uncovered <path>`: a user-facing file no feature covers. Shared code such as `api/internal/httpapi/` is uncovered on purpose. Decide which features the change reaches, run those, and name them in the pull request. If the change adds a feature, add its feature file first (see `features/README.md`).

Do not skip a selected feature because the change looks small.

## 2. Launch

```bash
$V/scripts/civic-verify up            # prints RUN_ID, WEB_URL, EVIDENCE
$V/scripts/civic-verify doctor <run-id>
```

Never drive a run whose doctor fails. Read Launch and Doctor in `stack.md` only when one of them fails.

## 3. Run the script

Use `OUT=$EVIDENCE/<id>`.

```bash
node $V/features/<id>.mjs --web-url "$WEB_URL" --out "$OUT"
```

It drives the feature in its own headless Chromium, prints each check, and writes `$OUT/script.json` and the screenshots it names. If a check fails, the feature is broken: stop and report the failing check and `$OUT/failure.png`.

When the change adds or fixes behavior a script can state, add a check for it to the script in the same change.

## 4. Prove it against the base

A script that passes shows the feature works. It does not show the change did anything. For a change that adds or fixes behavior:

```bash
node $V/scripts/verify-base.mjs up [--base origin/main]                # prints BASE_SHA, BASE_RUN_ID, BASE_WEB_URL
node $V/features/<id>.mjs --web-url "$BASE_WEB_URL" --out "$OUT/base"
node $V/scripts/verify-base.mjs compare "$OUT" "$OUT/base"
node $V/scripts/verify-base.mjs down
```

`up` checks out the merge base under `~/.cache/civic-verify/base/`, installs its web dependencies and starts its stack with its own `civic-verify`, which takes a few minutes. `compare` exits 0 only when the script passes on this checkout and a check fails on the base, and writes `$OUT/proof.json`. Exit 1 means not proven, and the message says why. Exit 2 means the base stack did not start.

Skip this step for a change that alters no behavior, such as a refactor, and say in the pull request that the script passes on both sides by design.

## 5. Look

Read every screenshot listed in `$OUT/script.json` and look at it as a visitor would: layout, alignment, overlap, truncated text, anything that reads wrong and that no check states. There are no numbered criteria for this step. If something looks off, open that page with the browser tool you have (see Drive in `stack.md`), find out what is wrong, and report it. A problem you can state as an exact value becomes a check in the script.

## 6. Explore on the recorded browser

A script proves what someone wrote down. Exploring finds what nobody did: you drive the feature yourself, differently each run, and check its rules as you go. Do this for every selected feature whose file has an `## Explore` section, after its script passes or after you have driven its recipe by hand. A feature whose Explore section says it is explored over HTTP needs no browser: use `civic-verify fetch`, then write `explore.md` the same way.

```bash
node $V/scripts/verify-browser.mjs start "$OUT" --url "$WEB_URL"       # prints CDP_URL
```

`verify-browser` starts one Chromium that records everything to `$OUT/video.webm`, with an overlay that draws the cursor, a ripple on every click and a caption naming each action, and an action log in `$OUT/actions.jsonl`. The `chrome-devtools` MCP server in `.mcp.json` and `.cursor/mcp.json` attaches to the same browser, because the CDP port is derived from the checkout's path. Two worktrees can do this at once.

1. Call `evaluate_script` with `() => window.__verifyOverlay.setSource("agent")`, so captions and the log say the agent acted.
2. Take up to 25 actions, unless the person asks for more: a hover, click, fill, key press, resize or navigation each. Work toward the feature's **Goals**, and change what its **Vary** list names: pick a different order, input, viewport or input device than the last run, and note what you picked. Act by uid from `take_snapshot`, never by coordinates, and `hover` before each `click` so the cursor reaches the target on the video. Take a snapshot only when you need a uid or need to see what changed; snapshots are the costly part.
3. After each action that changes the page, check the baseline rules in `features/README.md` and the feature's own **Rules**.
4. Stop at the budget or at the first broken rule. A broken rule is a finding. Keep the browser open long enough to capture it, then stop.

```bash
node $V/scripts/verify-browser.mjs stop "$OUT"
```

Write `$OUT/explore.md`: one line on what you varied, then a table with the columns `Rule`, `What you did` and `Result`, one row per rule, with `pass`, `fail` or `not run` as the last cell. Under a failure, list the last few actions that led to it; `actions.jsonl` has all of them. When a failure can be stated as an exact value, add it as a check to the feature's script in the same change, so it stays fixed.

If the `chrome-devtools` server is not loaded (MCP servers load when a session starts, once approved), report Explore as not run. Do not switch to another browser tool: the Claude browser pane and Cursor's browser are different, unrecorded browsers.

To put the script on the same video, run it against this browser before you explore:

```bash
node $V/features/<id>.mjs --web-url "$WEB_URL" --out "$OUT" --cdp "$CDP_URL"
```

The script paces itself for the camera when it is given `--cdp`.

Package the video only when the change is about motion or timing, when someone asks for video, or when a finding needs to be seen:

```bash
node $V/scripts/package-evidence.mjs "$OUT"                            # video.mp4, preview.gif, timeline.md
```

`package-evidence` fails when `video.mp4` is over 3 MB or `preview.gif` is over 5 MB: record fewer steps instead of raising the limits.

## 7. Confirm and report

For anything that reads or writes data, confirm it through a second, read-only view: `civic-verify fetch <run-id> api ...` or `civic-verify sql`. Then `civic-verify down <run-id>`; the evidence directory survives.

In the pull request's `## Verification`, for each feature: the checks from `script.json`, the verdict from `proof.json` or why there is none, what you saw in the screenshots, the results from `explore.md` with what you varied, and any `uncovered` files with the features you ran for them.

Never commit evidence to the pull request's branch. Once the pull request exists, publish it:

```bash
node $V/scripts/publish-evidence.mjs "$EVIDENCE" [--pr <number>] [--footer <markdown>]
```

It commits each feature directory's `script.json`, `proof.json`, screenshots, `video.mp4`, `preview.gif` and Markdown files to `claude/pr-assets/<pr-number>`, a branch that shares no history with the code and is never merged, then posts or updates the one pull request comment that starts with `<!-- verify-evidence`. Run it again after a later run to update that comment. `--footer` appends the attribution your tool's rules require; `--prefix` changes the `claude/` namespace. It needs `gh` signed in with write access. The `Pull request evidence cleanup` workflow deletes the branch when the pull request closes, and `make lint-evidence` fails if a recording is committed. Pull requests are public: record only seed data.

## Rules

- Inconclusive is not a pass, and a different path is not the same entry point. A step you could not run is reported as not run, with the reason.
- Never weaken a script to make it pass. A script that no longer matches the app is fixed in its own commit, with the reason.
- Kill only what you started: `verify-browser stop`, `verify-base down`, `civic-verify down`.
