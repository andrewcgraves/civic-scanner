# Agendawire

Tracks public meetings of Southern California transportation agencies and delivers agendas, transcripts, and AI summaries to subscribers.
A Go API and worker and a Next.js front end in one repo, sharing one OpenAPI contract.

## Layout

| Path | What |
| --- | --- |
| `openapi/v1.yaml` | The API contract. Source of truth for both sides. |
| `api/` | Go: `cmd/api` (HTTP API), `cmd/worker` (River jobs: ingestion, agency screening, audio, transcripts, summaries, webhook delivery), `cmd/migrate`. Migrations in `api/migrations/`. |
| `web/` | Next.js front end (pnpm). |
| `.github/` | CI, scripts, Dependabot, the ruleset for `main`. |
| `.railway/` | Railway infrastructure as code (`railway.ts`). |

## Prerequisites

- Go (version in `api/go.mod`)
- Node (version in `web/.nvmrc`) and pnpm (version in `web/package.json`). Node 25+ has no bundled Corepack: `npm install --global corepack && corepack enable`.
- Docker, for local Postgres and the S3-compatible store
- `ffmpeg` and `yt-dlp`, only to run audio jobs locally

## Quickstart

```sh
make install    # root and web dependencies and the pre-push hook (runs make prepush)
make dev-db     # Postgres on localhost:5432 (db/user/password: civic) and S3 on localhost:9090
make migrate    # goose and River migrations
make test       # unit tests
make prepush    # run before every push
make ci         # everything CI runs (needs Docker)
make smoke      # boot the seeded stack and check the public pages render (needs Docker)
```

`make help` lists every target.

Configuration comes from the environment only; nothing loads `.env` files. Copy `api/.env.example` to `.env` and export it, and `web/.env.example` to `web/.env.local`. `NEXT_PUBLIC_API_BASE_URL` includes the `/v1` prefix.

## OpenAPI-first

1. Edit `openapi/v1.yaml`.
2. `make generate`.
3. Commit the spec and generated code together. CI fails on drift.

## Feature flags

Unfinished work ships dark behind a boolean flag that defaults to off. Both sides use OpenFeature with PostHog in production.

- **Web:** register the key in `web/src/lib/flags/registry.ts`, then use `isFlagEnabled` / `requireFlag` (server) or `useFlag` (client, `SITE_FLAG_KEYS` only).
- **API and worker:** `featureflags.Enabled(ctx, "key")`.
- **Locally:** `FEATURE_FLAGS` (API) and `NEXT_PUBLIC_FEATURE_FLAGS` (web) take a comma-separated list, or `*` for all. They are ignored when a PostHog key is set.
- Create every new flag in PostHog, off.
- **Hiding an agency:** `agency-<slug>` flags listed in `api/internal/featureflags/agencies.go` hide an agency from everyone while off. The worker still checks it. People the flag is on for can open `/agencies/<slug>` and its meetings while signed in.
- Signing in on the website adds the person to PostHog with their WorkOS user id and email. A flag can be targeted at people if it is in `USER_FLAG_KEYS` on the website, or evaluated for a signed-in user by the API.
- The website's other flags (`SITE_FLAG_KEYS`), and every flag for signed-out visitors, are read for the `anonymous` identity through the Next.js data cache, refreshed every 30 seconds and kept when PostHog fails: a switch reaches the public pages within about a minute, without a deploy.

## Migrations

Goose SQL files in `api/migrations/`, expand and contract. An ordinary migration only adds what old code ignores; Squawk enforces it. Drops go in a later file containing `-- migration: contract`. Number a new file above everything on `main`.

The `migrations-compat` CI job runs the base branch's integration tests against the migrated schema to prove old code still works.

## CI and coverage

`.github/workflows/ci.yml` runs on pull requests and pushes to `main`; `ci-ok` is the one required check. Coverage minimums are 90% on both sides (Go combined unit and integration, web Vitest). `make coverage` (after `make dev-db`) checks them locally.

## Deploy

Merging to `main` deploys:

- **API and worker on Railway** (`civic-scanner`, `civic-scanner-worker`, `Postgres`). The API runs `/app/migrate up` before deploying; the worker waits at startup until the schema is current. Both wait for CI.
- **Web on Vercel** at https://agendawire.app (root `web`), with a preview per pull request. `web/vercel.json` holds the build settings (region `iad1`); environment variables are set in the Vercel dashboard or with `vercel env add <name> production`.
  - Vercel builds every commit on `main`, but a GitHub check in the project's Deployment Checks settings holds promotion to the production domain until `ci-ok` passes on that commit. Previews are not held.

When Railway reports a successful production deploy, the `Deploy check` workflow checks that production `/v1/healthz` is healthy at that commit and the home page loads. It skips until the `PRODUCTION_API_BASE_URL` (with `/v1`) and `PRODUCTION_WEB_URL` repository variables are set.

Change Railway settings in `.railway/railway.ts` through a pull request, never in the dashboard. The `Railway config` workflow comments the plan on the pull request and applies it on merge. An apply that would delete anything fails unless the pull request has the `railway-destructive` label. Secrets are declared with `preserve()` and set in the dashboard. A preserved variable with no value fails the apply unless `.railway/expected-unset.json` lists it. The API plays recordings with the `audio` bucket's read-only credentials; add them in the bucket's Credentials tab. Webhook subscriptions cannot be created until `WEBHOOK_SECRET_KEY` (`openssl rand -base64 32`) is set on `civic-scanner`. Set `VISITOR_ADDRESS_SECRET` (`openssl rand -base64 32`) to the same value on `civic-scanner` and on Vercel so the API rate limits each visitor rather than the website as a whole.

## Operations

Run an agency check now instead of waiting for the daily one:

```sh
railway ssh --service civic-scanner-worker -- /app/worker check-agency la-metro
railway ssh --service civic-scanner-worker -- /app/worker check-agency --all
```

**Daily check heartbeat.** Set `INGEST_HEARTBEAT_URL` on `civic-scanner-worker` to a dead-man's-switch URL; the worker sends it a GET after each completed daily agency check, and the service alerts when a day is missed.

**Rotating the webhook key.** On `civic-scanner`, move the old `WEBHOOK_SECRET_KEY` to `WEBHOOK_SECRET_KEY_PREVIOUS` and set a new key. Once both services have redeployed, run `railway ssh --service civic-scanner-worker -- /app/worker reseal-webhook-secrets`, then remove `WEBHOOK_SECRET_KEY_PREVIOUS` when it exits 0.

**Granting the paid plan.** To give someone the paid plan without Stripe, add a release condition for their WorkOS user id (`users.workos_user_id`), or for their email if PostHog lists them as a person, to the `paid-plan-granted` flag in PostHog.

**Queue alerts.** Every 15 minutes the worker logs each River queue's oldest available job age and jobs discarded in the last day, and logs `river queue alert` at error level when a threshold is crossed; set `QUEUE_ALERT_URL` on `civic-scanner-worker` to also POST each alert as JSON. Two hours after the daily agency check it sends one alert the same way, logged as `stale agency checks alert`, naming every live agency with no successful check in 48 hours.

**Backups.** Railway volume backups of `postgres-volume`: daily (kept 6 days) and weekly (kept 27 days). The schedule is not in `.railway/railway.ts`; manage it with `railway postgres pitr schedule list|set --service Postgres`. Take one by hand before a risky migration with `railway postgres pitr backup create --service Postgres`. The `audio` bucket is not backed up.

**Restoring.** Restore from the `Postgres` service's Backups tab. This mounts a new, date-stamped volume. Until it is reconciled:

1. Merge nothing that touches `.railway/`. The file still declares `postgres-volume`, so an apply would remount the old volume.
2. Check the data with `railway connect Postgres`, then redeploy both services so migrations roll forward.
3. Check that the backup schedule survived the restore.
4. Rename the volumes so the restored one is `postgres-volume`, temporarily declare the old one, and confirm `railway config plan` shows no destroy or remount before applying.
