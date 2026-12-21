---
name: verify
description: Prove a change to Agendawire works the way a visitor sees it, on the real stack (Go API and Next.js web on a disposable Postgres), and produce the checks, screenshots and optional video for its pull request. Use before opening or updating a pull request that touches web/, api/, migrations or the seed, or when asked to verify, demo, record or drive the site end to end. Picks the features to run from the diff, runs each feature's script, proves it against the base branch, then has you look at the screenshots.
---

# Verify

This file holds the loop. Each feature's recipe lives in `features/<id>.md`, with its script beside it as `<id>.mjs` when it has one, and you read a feature file only when it is selected. `stack.md` documents the stack, driving a feature by hand and the proof standards; read it when a step below sends you there. Run everything from the repo root with `V=.claude/skills/verify`. `civic-verify` below means `$V/scripts/civic-verify`.

To verify ingestion or the worker's commands, use the `verify-civic-worker` skill.

Prerequisites: Go, Node 26, pnpm, `make install` done in this checkout, Docker or a local Postgres, and Playwright 1.61 or later resolvable from Node (`require("playwright")`, with Chromium installed). Recording also needs ffmpeg.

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

## 6. Record, only when asked or when stills cannot show it

Record when the change is about motion or timing, or when the user or a reviewer asks for video.

```bash
node $V/scripts/verify-browser.mjs start "$OUT" --url "$WEB_URL"       # prints CDP_URL
node $V/features/<id>.mjs --web-url "$WEB_URL" --out "$OUT" --cdp "$CDP_URL"
node $V/scripts/verify-browser.mjs stop "$OUT"
node $V/scripts/package-evidence.mjs "$OUT"                            # video.mp4, preview.gif, timeline.md
```

`verify-browser` starts one Chromium with an overlay that draws the cursor, a ripple on every click and a caption naming each action. The script paces itself for the camera when it is given `--cdp`. `package-evidence` fails when `video.mp4` is over 3 MB or `preview.gif` is over 5 MB: record fewer steps instead of raising the limits.

The CDP port is derived from the checkout's path, so two worktrees can record at once. The `chrome-devtools` MCP server in `.mcp.json` and `.cursor/mcp.json` attaches to the same port. Use it only to put something you drive yourself on the video: call `evaluate_script` with `() => window.__verifyOverlay.setSource("agent")`, then `hover` and `click` by uid. It loads when a session starts, so if it is absent, record the script alone. The Claude browser pane and Cursor's browser are different, unrecorded browsers.

## 7. Confirm and report

For anything that reads or writes data, confirm it through a second, read-only view: `civic-verify fetch <run-id> api ...` or `civic-verify sql`. Then `civic-verify down <run-id>`; the evidence directory survives.

In the pull request's `## Verification`, for each feature: the checks from `script.json`, the verdict from `proof.json` or why there is none, what you saw in the screenshots, and any `uncovered` files with the features you ran for them.

Never commit evidence to the pull request's branch. Once the pull request exists, publish it:

```bash
node $V/scripts/publish-evidence.mjs "$EVIDENCE" [--pr <number>] [--footer <markdown>]
```

It commits each feature directory's `script.json`, `proof.json`, screenshots, `video.mp4`, `preview.gif` and Markdown files to `claude/pr-assets/<pr-number>`, a branch that shares no history with the code and is never merged, then posts or updates the one pull request comment that starts with `<!-- verify-evidence`. Run it again after a later run to update that comment. `--footer` appends the attribution your tool's rules require; `--prefix` changes the `claude/` namespace. It needs `gh` signed in with write access. The `Pull request evidence cleanup` workflow deletes the branch when the pull request closes, and `make lint-evidence` fails if a recording is committed. Pull requests are public: record only seed data.

## Rules

- Inconclusive is not a pass, and a different path is not the same entry point. A step you could not run is reported as not run, with the reason.
- Never weaken a script to make it pass. A script that no longer matches the app is fixed in its own commit, with the reason.
- Kill only what you started: `verify-browser stop`, `verify-base down`, `civic-verify down`.
