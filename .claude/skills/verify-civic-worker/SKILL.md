---
name: verify-civic-worker
description: Drive the real Civic Scanner worker (the River job runner in api/cmd/worker and its operator commands check-agency and set-role) on a disposable stack, ingest live agency sources with every paid service off, and capture proof. Use to prove a change to ingestion, source adapters, agenda extraction, the worker CLI or user roles works end to end, not just in unit tests.
---

# Verify the Civic Scanner worker

The worker is the part of Civic Scanner a visitor never sees directly. It checks each agency's public site, stores meetings, downloads and extracts agendas, and runs the paid steps (summaries, screening, audio, transcripts, webhook delivery). Operators reach it through two commands: `worker check-agency` and `worker set-role`. What the worker stores reaches visitors through the public site, so a worker proof ends on the site.

This skill builds on the `verify-civic-scanner` stack and its helper. Read `.claude/skills/verify-civic-scanner/SKILL.md` for `up`, `doctor`, `fetch`, `sql`, the browser recipe and the proof standards. Everything below runs from the repo root:

```bash
.claude/skills/verify-civic-scanner/scripts/civic-verify <command>
```

Below it is written `civic-verify`.

## Launch

```bash
civic-verify up [run-id]
civic-verify worker-up <run-id>
```

`up` builds `worker` and `extract` next to `api` and `migrate`, and seeds a user `verify-seed@example.com` (id `44444444-4444-4444-8444-444444444444`, role `user`) for `set-role`. The operator commands need only `up`. Ingestion also needs `worker-up`.

`worker-up` starts the worker with a scrubbed environment and `FEATURE_FLAGS=ingest-check-agencies`, nothing else. No LLM, Firecrawl, transcription, storage, Stripe, WorkOS or PostHog key can reach it, and every paid job is behind a flag that stays off. It blocks until the log has `"msg":"worker started"`, which comes after River starts and the flags load.

On start the worker runs the daily agency check at once (`RunOnStart`), so within seconds it fetches all six agencies' public sites, not just the one you ask for. That is read-only and free, but it is real traffic. Expect `agency checks enqueued` with `"agencies":6`.

## Doctor

```bash
civic-verify doctor <run-id>
```

With a worker started it adds two lines: the worker process is alive, and its log has `worker started`. Without one it prints `--    worker not started`. Never drive a run whose doctor has a `FAIL`.

## Drive

- **Operator commands:** `civic-verify worker <run-id> <args...>` runs the run's `worker` binary with the run's `DATABASE_URL` and the same flags, exactly as `railway ssh ... /app/worker <args>` does in production. It prints stdout and stderr and exits with the command's own code.
- **Jobs:** watch `civic-verify logs <run-id> worker`, or grep `~/.cache/civic-verify/<run-id>/logs/worker.log`. It is JSON, one object per line. Match on `"msg":"..."` and on the fields `agency_slug`, `job_id`, `trigger` (`manual` or `scheduled`) and `meeting_id`.
- **Stored state:** `civic-verify sql <run-id> "<query>"` on `meetings`, `agenda_versions`, `users` and `river_job` (`kind`, `state`, `errors`).
- **What a visitor sees:** `civic-verify fetch <run-id> web /agencies/<slug> <name>` and `/meetings/<id>`, or the browser pane recipe in the other skill.

Read `features/README.md`, then the matching feature file.

## Evidence

Evidence lands in `~/.cache/civic-verify/<run-id>/evidence/`, shared with the site skill. `worker` writes `worker-<time>-<pid>.cmd` (arguments, flags, time), `.out`, `.err` and `.exit`. `down` copies `worker.log` there.

Proof standards, on top of the site skill's:

- Drive the operator path: the `worker` command and the running worker. Never insert `river_job` rows or call job code directly.
- A job proof cites the log line with its `job_id` and `trigger`, the stored rows from `sql`, and the page that shows them. A log line alone proves nothing reached a visitor.
- Tell manual from scheduled. The start-up daily check processes the same agencies, so a manual-check proof cites the `"trigger":"manual"` lines.
- Never turn on another flag or add a key to make a journey pass. Report it under `features/not-drivable.md` instead.

## Cleanup

```bash
civic-verify down <run-id>
```

It stops the worker and its children (an `extract` subprocess while an agenda is being read), then the site stack, from recorded pids. Evidence survives, including `worker.log`. Check with `civic-verify list` and `ls ~/.cache/civic-verify/<run-id>/evidence`.

## Helpers

- `.claude/skills/verify-civic-scanner/scripts/civic-verify`: `worker-up` and `worker` are the worker commands. The rest are shared with the site skill. Run it with no arguments for usage.
- `.claude/skills/verify-civic-scanner/scripts/seed.sql`: seed rows, including the `set-role` user.
