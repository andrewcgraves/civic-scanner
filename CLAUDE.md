# Agendawire

`make help` lists the commands. `make prepush` must pass before every push; when a change touches migrations, the store or jobs, run `make ci` too (needs Docker).

- Write no comments in code or config. Name and structure the code instead. `make lint-comments` fails on any comment except the tool directives `.github/scripts/check-comments.mjs` lists; add to that list only a directive a tool reads.
- The API contract is `openapi/v1.yaml`: change it there, then `make generate`.
- `README.md` is a short getting-started page: setup, the workflow, deploy and the few operational commands, a line or two each. No design notes, rationale or per-feature write-ups.
- Pull requests are public. Leave out how the work was produced, review findings and raw test logs. `make check-pr-body` checks a body against the template.
