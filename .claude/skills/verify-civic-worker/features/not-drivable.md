# Not drivable locally

These worker jobs call paid services or deliver to the internet, so this skill keeps them off. Each is listed with the precondition it needs, so a report can name it.

## Sub-features

- `summarize-agenda` and `summarize-transcript`: flags `ingest-summarize-agendas`, `ingest-summarize-transcripts`. Need an LLM key (`AI_GATEWAY_API_KEY` or `ANTHROPIC_API_KEY`).
- `agenda-changes`: flag `ingest-agenda-changes`. Describes changes between agenda versions with the LLM.
- `screen-agency`: flag `agency-screening`. Uses Firecrawl (`FIRECRAWL_API_KEY`).
- `download-audio` and `transcribe`: flags `ingest-download-audio`, `ingest-transcribe`. Need `STORAGE_*`, `ffmpeg`, `yt-dlp`, the `limit` binary and a transcription key.
- `webhook-delivery` and `directed-prompts`: flags `webhook-subscriptions`, `webhook-directed-prompts`. Need `WEBHOOK_SECRET_KEY`, a subscription created by a signed-in user, and a public HTTPS receiver.

## How to get to it (user POV)

- Production runs them from the same worker once their flags are on in PostHog.

## Driving it with civic-verify

- **Confirm they are off.** After `worker-up`, `worker.log` has `agenda summary skipped: flag off` and the `not swept: flag off` lines, and `civic-verify sql <run-id> "select kind, state, count(*) from river_job group by 1, 2"` has no `screen_agency`, `download_audio`, `transcribe_audio` or `deliver_webhook` rows.
- **Everything else.** Not drivable. Report each as unverified, with its precondition above.

## Gotchas

- Do not add keys or turn on these flags in a run to get past this. They spend money or send real requests.
- Webhook delivery refuses loopback and private addresses on purpose (`netguard`), so a local receiver cannot stand in for a subscriber.
- Subscriptions also need a WorkOS session to create, which `features/signed-in.md` in the `verify` skill covers.
