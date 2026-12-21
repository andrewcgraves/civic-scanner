# Runbooks

One runbook per user-facing feature. `verify-select.mjs` picks them from the diff; read a runbook only when it is selected.

The baseline is `verify-civic-scanner`'s: a run started with `civic-verify up` whose doctor passes, seeded from `scripts/seed.sql` (six agencies, three `la-metro` meetings). Its `features/` files describe each page in detail; a runbook says how to prove one journey and links to them instead of repeating them.

## Contract

Each runbook is `runbooks/<id>.md` with this frontmatter:

```yaml
---
id: <id>
covers:
  - <glob of a source path whose change should rerun this runbook>
script: runbooks/<id>.mjs
---
```

`covers` globs use `**` and `*`; brackets are literal, so `web/src/app/meetings/[id]/**` matches the route folder.

Then exactly these H2 sections, in this order:

- `Journey`: the user-visible behavior and how a visitor reaches it.
- `Scripted`: what `runbooks/<id>.mjs` does and checks, ending in the handoff state. The script reaches that state deterministically with Playwright over the recorded browser's CDP endpoint, using `scripts/drive-lib.mjs` (`goto`, `chapter`, `click`, `check`).
- `Explore`: the part an agent drives with Chrome DevTools MCP from the handoff state, as numbered steps, each with a pass criterion that can be observed (URL, `aria-current`, `open`, text in the snapshot). Explore covers what a script cannot judge well or what should be exercised differently each run: other viewports, keyboard paths, edge states.
- `Second view`: the read-only API or SQL check.
- `Gotchas`.

Write a new runbook when `verify-select` reports an `uncovered` file for a feature you changed. Prove it end to end once (launch, script, explore, package) before relying on it.

## Runbooks

- [meeting-outline](./meeting-outline.md): the meeting page's "On this page" rail and its mobile disclosure, reached from the home page.
