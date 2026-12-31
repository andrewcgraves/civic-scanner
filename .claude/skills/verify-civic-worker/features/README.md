# Agendawire worker verification map

This directory is the maintained source for verifying the worker: its operator commands and the jobs that turn agency websites into meetings and agendas. Read this index before driving the worker, then use the matching feature file as the recipe.

## Baseline preconditions

- A run started with `civic-verify up`, whose `civic-verify doctor <run-id>` passes. The `verify` skill's baseline holds: seven agencies, four seed meetings for `la-metro`, all site flags on.
- The seed user `verify-seed@example.com` (id `44444444-4444-4444-8444-444444444444`, WorkOS id `user_verify_seed`) with role `user`.
- For job features, `civic-verify worker-up <run-id>` has run and doctor shows the two worker lines `ok`. The worker has only `ingest-check-agencies` on.
- Network access to the agencies' public sites. Ingestion reads live data, so meeting titles, counts and dates change from run to run. Assert the shape, never a fixed title.
- Never drive a run this verification did not start.

## Driving conventions

- Operator commands go through `civic-verify worker <run-id> <args...>`. Its exit code is the command's.
- Jobs are observed in `logs/worker.log` by `"msg"`, `job_id` and `trigger`, and in the database with `civic-verify sql`.
- A job journey ends on the site: `civic-verify fetch <run-id> web ...` or the browser pane.

## Proof and skip reporting

- Command proof is the `worker-*.cmd`, `.out`, `.err` and `.exit` files, plus a `sql` view of the state the command changed.
- Job proof is the log line with its `job_id`, the stored rows, and the page that shows them.
- If a journey needs a flag, key or receiver this skill keeps off, report it as not verified, with the precondition, and point to `not-drivable.md`. Never report it as verified through another path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the behavior an operator or visitor observes, then exactly four H2 sections in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with civic-verify`, `Gotchas`.

## Features

- [Manual agency check](./manual-agency-check.md): `worker check-agency <slug>` and `--all`, the refusals, and the meetings and agendas it brings onto the site.
- [Scheduled ingestion](./scheduled-ingestion.md): the daily check the worker runs on start, agenda download and extraction, the size cap, and the stale check report.
- [Set a user's role](./set-role.md): `worker set-role <user> (user | admin)` and its refusals.
- [Not drivable locally](./not-drivable.md): summaries, agenda change notes, screening, audio, transcripts and webhook delivery.
