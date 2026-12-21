# Pilot evidence

Recorded by the `verify` skill for this pull request. This folder is removed before merge.

- `meeting-outline/`: the pilot runbook. `video.mp4` is the full run (scripted part, then the agent's exploration through Chrome DevTools MCP), `preview.gif` the same at lower quality, `timeline.md` every action with its time and who did it, `script.json` the scripted checks, `explore-results.jsonl` the exploration criteria, `explore-mcp-calls.md` each Chrome DevTools MCP tool call and its response.
- `devtools-mcp-only/`: the same overlay recorded with Chrome DevTools MCP alone, injected with `navigate_page` `initScript` and recorded with `screencast_start`, no Playwright.
