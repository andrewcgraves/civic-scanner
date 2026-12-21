# Set a user's role

An operator runs `worker set-role <user-id or email> admin` to let a signed-in user use the admin routes, or `... user` to take that away. The command prints the change and exits. The API reads the role on every request, so it applies on the user's next request.

## Sub-features

- `promote`: `set-role verify-seed@example.com admin` prints `role is now admin (was user)`.
- `idempotent`: running it again prints `role was already admin; nothing changed`.
- `demote`: `set-role 44444444-4444-4444-8444-444444444444 user` prints `role is now user (was admin)`.
- `refusals`: an unknown user, a bad role, or a bad user reference exits 1 and changes nothing.

## How to get to it (user POV)

- Production: `railway ssh --service civic-scanner-worker -- /app/worker set-role <user> admin`.
- Here: `civic-verify worker <run-id> set-role <user> admin`. Needs only `up`.

## Driving it with civic-verify

Preconditions: baseline (the seed user exists with role `user`).

- **promote.** `civic-verify worker <run-id> set-role verify-seed@example.com admin` exits 0 and prints `user 44444444-4444-4444-8444-444444444444: role is now admin (was user)` and `email verify-seed@example.com, WorkOS user user_verify_seed`. Confirm with `civic-verify sql <run-id> "select id, email, role from users"`: `admin`.
- **idempotent.** Run the same command again: `role was already admin; nothing changed`, exit 0.
- **demote.** `civic-verify worker <run-id> set-role 44444444-4444-4444-8444-444444444444 user` prints `role is now user (was admin)`. `sql` shows `user`.
- **refusals.** Each exits 1 and `sql` shows the role unchanged:
  - `set-role nobody@example.com admin` prints `no user matches; a user exists only after signing in once; nothing changed`.
  - `set-role verify-seed@example.com owner` prints `invalid role: "owner", want "user" or "admin"` after the usage line.
  - `set-role not-an-email admin` prints `"not-an-email" is neither a user id nor an email`.

## Gotchas

- The effect on the admin pages cannot be shown here: `/admin/agency-submissions` needs a WorkOS session. The `users.role` row is the proof. See `features/signed-in.md` in the `verify` skill.
- Users exist only after a first sign-in, so the seed user is the only one. Do not insert others mid-journey.
