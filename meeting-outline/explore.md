# Explore results

Driven through the `chrome-devtools` MCP server loaded from `.mcp.json` (chrome-devtools-mcp 1.17.0), attached to the recorded browser on 127.0.0.1:9333. Each click was preceded by `hover` on the same uid.

| # | Action | Criterion | Observed | Result |
|---|---|---|---|---|
| 1 | Rail "Transcript" | hash `#recording-1-transcript`, only "Transcript" current | `#recording-1-transcript`, `["Transcript"]` | pass |
| 2 | Rail "1:00:00" | hash `#transcript-1-3600`, only "1:00:00" current, anchor 0 to 200 px from the top | `#transcript-1-3600`, `["1:00:00"]`, 36 px | pass |
| 3 | "Back to top" | hash `#main`, nothing current | `#main`, `[]` | pass |
| 4 | `emulate` 390x844x2, mobile, touch | rail hidden, disclosure visible | width 390, rail hidden, disclosure visible and closed | pass |
| 5 | Disclosure "On this page" | `details` open | open | pass |
| 6 | Disclosure "What happened" | hash `#what-happened`, heading 0 to 200 px from the top | `#what-happened`, 24 px | pass |
| 7 | `emulate` reset | rail visible | width 1440, rail visible | pass |
