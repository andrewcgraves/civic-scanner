# The verification stack

Read this when a run will not start, when you drive a feature by hand, or when you need the proof standards. The loop itself is in `SKILL.md`.

Agendawire's user surface is the public website: the home page, `/agencies`, `/agencies/<slug>`, `/meetings/<id>` and `/agencies/<slug>/feed.xml`. The web app renders each page on the server from the Go API (`/v1/...`), which reads Postgres. Signed-in pages (dashboard, subscriptions, billing, suggest an agency, admin) need a WorkOS tenant and cannot be driven locally; see `features/signed-in.md`.

Everything below goes through one helper, run from the repo root:

```bash
.claude/skills/verify/scripts/civic-verify <command>
```

Below it is written `civic-verify`.

## Launch

Prerequisites: Docker running (`docker info` succeeds) or a local Postgres install (`initdb` on `PATH` or under `/usr/lib/postgresql/*/bin`), Go, Node 26 and pnpm, and `make install` done in this checkout.

```bash
civic-verify up [run-id]
```

This starts a run that shares nothing with `make dev-db`:

1. a `postgres:18` container `civic-verify-<run-id>` on a random free port (never 5432). Without Docker, as in cloud sandboxes, it runs the local Postgres's `initdb` and `pg_ctl` into a throwaway data directory instead, as the `postgres` user when run as root. `CIVIC_VERIFY_PG=docker|native` forces one and `CIVIC_VERIFY_PG_BIN` names the bin directory; the local install may be older than 18,
2. builds `api`, `migrate`, `worker` and `extract` from this checkout with version `verify-<sha>[-dirty]`,
3. applies goose and River migrations (the agencies come from migrations 00002, 00030 and 00032),
4. loads `scripts/seed.sql`: four LA Metro meetings with their agendas and recordings, one feed event and one user (see `features/README.md`),
5. starts the API with `FEATURE_FLAGS=*` (`CIVIC_VERIFY_API_FLAGS` replaces the list), then `next dev` with `NEXT_PUBLIC_FEATURE_FLAGS=*`, both with a scrubbed environment so your shell's PostHog or WorkOS keys never leak in.

Ready means the home page lists agencies, not just that a port answers. `up` blocks until then (up to about 3 minutes on a cold `next dev`) and prints:

```
RUN_ID=...
WEB_URL=http://127.0.0.1:<port>
API_URL=http://127.0.0.1:<port>/v1
EVIDENCE=~/.cache/civic-verify/<run-id>/evidence
LOGS=~/.cache/civic-verify/<run-id>/logs
```

One web instance per checkout: `next dev` locks `web/.next`, so `up` refuses if another run, or your own `pnpm dev`, is serving from this checkout's `web/`. Use that run, stop it, or work in another worktree. API and database runs are fully isolated.

`up` fails loudly and names the step (Docker down, missing `node_modules`, migration error, seed error, readiness timeout). After a failed `up`, run `civic-verify down <run-id>` before retrying.

## Doctor

```bash
civic-verify doctor <run-id>
```

Read-only. It checks the run belongs to this checkout, Postgres is running and accepts TCP connections, the API and web processes are alive and own their ports, `/v1/healthz` is `ok` and reports this run's build version, the home page renders the agency list, and all four seed meetings exist. It exits non-zero on any `FAIL`. Run it first, and again whenever something looks off. Never drive a run whose doctor fails. `civic-verify list` shows every run and whether it is alive.

## Drive

Two harnesses, both against `WEB_URL`:

- **HTTP** (always available): `civic-verify fetch <run-id> web <path> <name>` saves the status, headers and body of a server-rendered page to evidence. Use `api` instead of `web` to hit `API_URL`. Pages are server-rendered, so the body has the real markup. Match visible text as `>Text<`, or use ARIA attributes such as `aria-label="Upcoming meetings"`. The page also embeds an RSC payload that repeats strings, so count matches only in the markup.
- **Browser pane** (Claude desktop app, `mcp__Claude_Browser__*` tools): `preview_start` with `url: WEB_URL`, then `read_page` with `filter: "all"` for the ARIA tree, `computer` `left_click` on a `ref`, and `screenshot`. Click links by the `ref` that `read_page` gives. Agency and meeting rows are links whose accessible name is empty: the link wraps generic title text, so `find "LA Metro"` returns the text node, not the link. Take the parent `link` ref with `href="/agencies/la-metro"`. When `tabs_context` says the pane is hidden, `read_page` with `filter: "interactive"` returns almost nothing. Use `filter: "all"`.

Read the database through `civic-verify sql <run-id> "<query>"`. It saves the query and its output to evidence. Use it only to observe state. Make every change through the user path. The one exception is backdating `agencies.last_checked_at` before `worker-up`, for `stale-check-report` in the `verify-civic-worker` skill, because no user path makes a check old.

Logs: `civic-verify logs <run-id> api` or `civic-verify logs <run-id> web`.

The feature map in `features/` holds the per-feature recipes. Read `features/README.md` first. A feature with a `script` in its frontmatter is driven by that script, as `SKILL.md` describes.

## Evidence

Everything for a run lives in `~/.cache/civic-verify/<run-id>/evidence/`. `fetch` writes `<name>.request` (URL, status, time), `<name>.headers` and `<name>.body`. `sql` writes `sql-<time>.query` and `sql-<time>.txt`. For browser proof, write the `read_page` excerpt you rely on to `<name>.aria.txt` with the feature ID and the click path, and copy the screenshot file that the tool result names to `<name>.jpg`.

Proof standards:

- Drive the real user path: links from the page, not hand-typed URLs, when the feature is "get there from X". Never use test-only endpoints or internal setters.
- Capture the action and the result: the page you started on, what you clicked, and the page you landed on.
- For anything that writes, confirm the stored state with a second, read-only view: an API `fetch` or `sql`.
- Seed only through `scripts/seed.sql` and migrations. Add a precondition there, never in the middle of a journey.
- `up` does not start the worker (ingestion, screening, audio, transcripts, summaries, webhook delivery). To verify ingestion or the worker's commands, use the `verify-civic-worker` skill, which starts it with every paid step off. Never start it any other way to make a journey pass.

## Cleanup

```bash
civic-verify down <run-id>
```

It stops the process trees this run started, found from the pids it recorded, never by process name. That includes `next-server`, which `next dev` starts in its own process group. It then removes the run's container and its volume, or stops the native Postgres and deletes its data directory, copies `api.log`, `web.log`, `migrate.log` and `seed.log` into evidence, and deletes the run's state. The evidence folder survives. Check afterwards with `civic-verify list` (the run is gone) and `ls ~/.cache/civic-verify/<run-id>/evidence`.

Close any browser pane tab you opened with `tabs_close`.

## Helpers

- `scripts/civic-verify`: the commands above, plus `worker-up` and `worker`, which the `verify-civic-worker` skill documents. Run it with no arguments for usage.
- `scripts/seed.sql`: the seed rows. It is safe to re-run, because every insert uses `ON CONFLICT DO NOTHING`.
