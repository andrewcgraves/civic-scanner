# Manual agency check

An operator runs `worker check-agency la-metro` to check one agency now instead of waiting for the daily check. The command enqueues a `check_agency` job and exits. The running worker fetches the agency's public calendar, stores the meetings in the check window, downloads each agenda, and the meetings appear on the agency page with their agenda link.

## Sub-features

- `check-one`: `check-agency <slug>` enqueues one manual check and prints its job id.
- `check-all`: `check-agency --all` enqueues one per live agency with a source adapter: `la-metro`, `lossan`, `metrolink`, `octa`, `rctc`, `sbcta`, `sandag`, `vctc`.
- `duplicate`: a second `check-agency <slug>` while the first is waiting or running prints `not enqueued again`.
- `refusals`: an unknown slug, a missing argument, and the flag being off each exit 1 and enqueue nothing.
- `ingested-on-site`: the meetings and agenda the check stored show on `/agencies/<slug>` and `/meetings/<id>`.

## How to get to it (user POV)

- Production: `railway ssh --service civic-scanner-worker -- /app/worker check-agency la-metro`.
- Here: `civic-verify worker <run-id> check-agency la-metro`.

## Driving it with civic-verify

Preconditions: baseline. `refusals`, `duplicate` and `check-all` need only `up`: run them before `worker-up`, while nothing picks the jobs up. `check-one` and `ingested-on-site` need `civic-verify worker-up <run-id>`, which then runs whatever is queued.

- **check-one.** `civic-verify worker <run-id> check-agency la-metro` exits 0 and prints `la-metro: enqueued manual check, job <N>`. In `worker.log`, find `"msg":"agency check triggered manually"` with `"job_id":<N>`, then `"msg":"agency checked"` with `"job_id":<N>`, `"trigger":"manual"`, `"agenda_cutoff":"bypassed"` and counts `meetings`, `created` and `agendas_enqueued`. Then `"msg":"agenda processed"` lines with `"trigger":"manual"` and a `meeting_id`.
- **Stored state.** `civic-verify sql <run-id> "select m.id, m.title, m.starts_at, av.version from meetings m join agencies a on a.id = m.agency_id left join agenda_versions av on av.meeting_id = m.id where a.slug = 'la-metro' and m.source_id not like 'verify-seed-%'"` lists the ingested meetings. Each one with a processed agenda has `version` 1.
- **ingested-on-site.** Take one ingested meeting id with an agenda. `civic-verify fetch <run-id> web /agencies/la-metro <name>` has `>Title<` for it and `href="/meetings/<id>"`. `civic-verify fetch <run-id> web /meetings/<id> <name>` shows the title, `>Agenda<`, `Read the original agenda from` and an `href` equal to the `documentUrl` that `civic-verify fetch <run-id> api /meetings/<id> <name>` returns.
- **duplicate.** Before `worker-up`, run `check-agency la-metro` twice. The second prints `la-metro: not enqueued again, manual check job <N> is still available` and `0 manual check(s) enqueued on queue "default", 1 already waiting or running`.
- **check-all.** `civic-verify worker <run-id> check-agency --all` prints one line per adapter slug, `enqueued manual check, job <N>` or `not enqueued again` for one already queued, then `<n> manual check(s) enqueued`. `civic-verify sql <run-id> "select id, state, args->>'agency_slug' from river_job where kind = 'check_agency' order by id"` shows one `available` row per slug.
- **refusals.** Each exits 1, and `civic-verify sql <run-id> "select count(*) from river_job where kind = 'check_agency'"` does not change:
  - `check-agency nowhere` prints `agency "nowhere" is unknown or not live; nothing enqueued (live agencies with a source adapter: ...)`.
  - `check-agency` with no argument prints `usage: worker check-agency (<agency-slug> | --all)`.

## Gotchas

- The worker runs the daily check on start, so every agency is checked once with `"trigger":"scheduled"` too. A manual proof cites only `"trigger":"manual"` lines and its own `job_id`.
- Live data: titles and counts change. A run on 2026-11-30 stored 2 LA Metro meetings and 1 agenda. Zero meetings in the window is a real outcome to report, not a failure to work around.
- The flag-off refusal (`feature flag ingest-check-agencies is off`) cannot be shown: the helper always passes that flag, and changing it would weaken the run.
- `summary` stays `null` and the page's Summary section has no text: summaries need an LLM key. See `not-drivable.md`.
