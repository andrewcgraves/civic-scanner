# Record a feature on video

Read this when someone asks to see a feature working. It needs a running stack (`civic-verify up`, see `SKILL.md`) and `node $V/scripts/verify-setup.mjs --check` passing. `OUT` is `$EVIDENCE/<id>`.

A script shows everything that has a known answer. You then spend a small budget on what it did not touch, in the same recorded browser. Packaging turns the recording into `video.mp4`, `preview.gif` and `evidence.html`, a page with the video, clickable steps and every result.

This file and `features/<id>.md` are all you need to read.

## 1. Record the script

```bash
node $V/scripts/verify-video.mjs start <id> --web-url "$WEB_URL" --out "$OUT"
```

It prints what the script proved, the controls on the visited pages that nobody used, and any problem the recorder saw. If the script fails, that is the finding: skip to step 3.

If `features/<id>.mjs` does not exist, write it first (see `features/README.md`). It is written once, and every later video of the feature reuses it. To show someone a feature without exploring it, use `run` instead of `start` and stop there: it needs no agent.

## 2. Explore

Drive the recorded browser from the shell with `D="node $V/scripts/devtools-cli.mjs"`. The page id is 1. Take up to 12 actions. An action is a click, fill, key press, navigation or resize.

```bash
STATE='() => window.__verifyOverlay.state()'
$D navigate_page 1 --url "$WEB_URL/some/page"
$D take_snapshot 1
$D click 1 <uid>; $D evaluate_script "$STATE" --pageId 1
$D press_key 1 Tab; $D evaluate_script "$STATE" --pageId 1
$D emulate 1 --viewport 390x844x1,mobile
```

- Go to every page under `PAGES NOT VISITED YET` first, one `navigate_page` each, and check the feature file's **Rules** there. A rule read on one page has not been checked on the others.
- Then work from the `NOT TOUCHED YET` list and the feature file's **Goals**. Do not repeat what the script proved, and do not spend actions on what the feature file lists as **Known**.
- Read what the page says after each action, not only where it went: does each label, heading and state fit what you just did?
- `take_snapshot` once per page to get uids, then act by uid. Never act by coordinates. Uids stay valid until the page is replaced.
- Follow each action with `state()`. It waits for scrolling to stop, then returns the URL, heading, where the hash's target is, current links, open disclosures, disabled buttons, focus, sideways scroll and every problem recorded so far. It costs far less than a snapshot. Take a screenshot only for something you have to see.
- Chain several actions with their `state()` calls in one command when none depends on what an earlier one shows.
- For a phone, `emulate` with viewport `390x844x1,mobile`; for desktop, `1440x900x1`. `resize_page` does nothing in this browser, even though it reports success.
- Look for what no recorder can judge: a control that does the wrong thing, a label that no longer matches, a link to the wrong place, a state that doesn't come back.
- Watch something that moves for at most 10 seconds.
- Before an action worth explaining, caption it: `$D evaluate_script '() => window.__verifyOverlay.note("Opening the agenda on a phone")' --pageId 1`.

Then read the errors once, after your last action. The recorder already reports uncaught errors, console errors, failed requests and 4xx and 5xx answers. It can't judge a warning or an answer that arrives as 200 with an error in its body, so read those yourself, from the first page of the script on:

- With the `chrome-devtools` MCP server, which only reads: `list_console_messages` with `types: ["error", "warn"]` and `includePreservedMessages: true`, and `list_network_requests` with `resourceTypes: ["fetch", "xhr"]` and `includePreservedRequests: true`.
- Without it, as in a cloud agent that does not load it: `$D errors` prints both lists.
- Open what looks wrong, and every request whose answer the page may have ignored, with `get_network_request` or `get_console_message` and its id.
- A failed request, an error, or a warning from the site's own code that something was skipped or failed is a finding even when the page looks right. Say in it what a visitor would notice, or that they would notice nothing.

Do not use another browser tool. Only this browser is recorded.

## 3. Finish

Write `$OUT/explore.json`:

```json
{
  "varied": "phone width, keyboard only",
  "rules": [{ "rule": "Back returns to the agency page", "did": "opened two meetings and went back", "result": "pass" }],
  "findings": [{ "title": "Show agenda does not open on a phone", "detail": "the steps, what you expected and what happened" }],
  "expected": ["HTTP 404: /agencies/no-such-agency"]
}
```

`result` is `pass`, `fail` or `not run`. `findings` holds only behavior you saw break. `expected` lists recorded problems you caused on purpose. Leave the file out if you did not explore.

```bash
node $V/scripts/verify-video.mjs finish <id> --out "$OUT"
```

It prints the verdict and the files. Report those and stop: the video needs no second look, and the recipe ends here. When a finding can be stated as an exact value, say which check would catch it. Add that check to the script when you fix the bug, so the video shows it passing.
