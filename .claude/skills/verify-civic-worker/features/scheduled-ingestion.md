# Scheduled ingestion

When the worker starts, and every day at `INGEST_CHECK_HOUR_UTC` (13:00 UTC by default), it enqueues a check of every live agency. Each check stores the meetings in its window and enqueues `process_agenda` for agendas that are new or still inside the refresh grace. `process_agenda` downloads the agenda (HTML or PDF), extracts its text with the `extract` binary, and stores a version.

## Sub-features

- `daily-check`: `enqueue_agency_checks` inserts one `check_agency` per live agency with a source adapter.
- `adapters`: Legistar (`la-metro`, `lossan`, `octa`), Granicus (`metrolink`), PrimeGov (`sbcta`), eSCRIBE (`sandag`), and the custom `rctc` and `vctc` adapters.
- `agenda-extract`: PDF and HTML agendas become `agenda_versions` rows with `extracted_text`.
- `size-cap`: an agenda over the fetch size limit is cancelled, not retried.
- `paid-steps-skipped`: summary, transcription and audio sweeps log that their flag is off and do nothing.
- `stale-check-report`: on start, and daily two hours after the check, `report_stale_agencies` logs one error naming every live agency with a source adapter and no successful check in 48 hours.

## How to get to it (user POV)

- Production: it happens on its own. The worker logs `agency checks enqueued` daily.
- Here: `civic-verify worker-up <run-id>` and wait. No command is needed.

## Driving it with civic-verify

Preconditions: baseline and `worker-up`. `stale-check-report` needs its backdating done between `up` and `worker-up`.

- **daily-check.** `worker.log` has `"msg":"agency checks enqueued"` with `"agencies":8,"inserted":8`, then eight `"msg":"agency checked"` lines with `"trigger":"scheduled"` and `"agenda_cutoff":"applied"`, one per `agency_slug`.
- **adapters.** `civic-verify sql <run-id> "select a.slug, count(m.*) from agencies a left join meetings m on m.agency_id = a.id and m.source_id not like 'verify-seed-%' group by a.slug order by 1"`. An agency with zero meetings and no `"msg":"agency checked"` line for it failed: look for its `WARN` or `ERROR` lines, such as `agency check cancelled`.
- **agenda-extract.** `"msg":"agenda processed"` lines with `"created":true` and `content_type`. `civic-verify sql <run-id> "select meeting_id, version, length(extracted_text) from agenda_versions"` shows non-empty text. Then fetch one `/meetings/<id>` page and find `>Agenda<`.
- **size-cap.** `civic-verify sql <run-id> "select id, args->>'meeting_id', errors from river_job where kind = 'process_agenda' and state = 'cancelled'"`. The error reads `response exceeds size limit: <n> bytes, limit 134217728`.
- **paid-steps-skipped.** `worker.log` has `agenda summary skipped: flag off`, `agenda summaries not swept: flag off`, `transcriptions not swept: flag off` and `transcript summaries not swept: flag off`.
- **stale-check-report.** Before `worker-up`, run `civic-verify sql <run-id> "update agencies set last_checked_at = now() - interval '3 days' where slug in ('metrolink', 'vctc')"`. After `worker-up`, `worker.log` has one `"level":"ERROR","msg":"stale agency checks alert"` line with `"value":"metrolink,vctc"` and an `alert` text giving each agency's `none since` time. Once both have an `agency checked` line (a cancelled or retried check does not count), `civic-verify sql <run-id> "select slug, last_checked_at from agencies order by 1"` shows them at the current time. Without the backdating the line is `no stale agency checks`.

## Gotchas

- `sbcta` publishes compiled agenda packets larger than the 128 MiB fetch cap, so on 2026-11-30 one of its agendas was cancelled with the size error and another ran for minutes. That is production behavior, not a verification failure.
- `vctc` logs a `WARN` per older post with no meeting date (`board meeting post has no meeting date`). Expected.
- `rctc` agendas can be over 15 MB. Give `process_agenda` a minute before calling a job stuck. `river_job.state = 'running'` with no error is still in progress.
- `sandag` agenda PDFs answer direct requests with 403 (a Cloudflare challenge), so without a Firecrawl key its `process_agenda` jobs are cancelled with `returned 403 Forbidden` while its meetings are still stored. Expected.
- `la-metro` and `octa` can log `agency check cancelled` with `webapi.legistar.com returned 403 Forbidden` (seen 2026-12-30), and their `last_checked_at` stays put. Legistar refuses direct requests, and there is no Firecrawl key here to fall back on. Production has one, so this does not show that production is failing.
- Nothing here can prove the 13:00 UTC schedule itself, or the report's two hours later. Only the start-up runs are observable.
- The report runs once per daily slot, so restarting the worker does not log it again. Use a new run to repeat it. `QUEUE_ALERT_URL` is not set here, so the POST is not shown.
