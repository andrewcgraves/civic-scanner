# Set up a machine for verify

Every machine needs the same things. `node .claude/skills/verify/scripts/verify-setup.mjs --check` lists what is missing and how to fix it.

| Need | Why |
| --- | --- |
| Node 26, Go, pnpm, `make install` | run the site |
| Docker running, or Postgres installed (`initdb`) | the disposable database |
| ffmpeg with libx264 | the video |
| Playwright, Chromium and chrome-devtools-mcp at the pinned versions | the recorded browser; `verify-setup.mjs` installs them under `~/.cache` |

No secrets are needed. The stack runs on seed data.

## Your own computer

1. `make install`
2. `node .claude/skills/verify/scripts/verify-setup.mjs`
3. Approve the `chrome-devtools` server when the agent asks. Claude Code reads `.mcp.json` and Cursor reads `.cursor/mcp.json`. Both start the same server. It can only read the console and the network of the recorded browser; the agent drives the browser from the shell.

To record two features at once from one checkout, give each its own `VERIFY_CDP_PORT`. Two at once on the same port is refused.

## Cursor cloud agents

1. `.cursor/environment.json` builds `.cursor/Dockerfile` and runs both install steps. Postgres is installed in the image, so Docker is not needed.
2. Nothing else is needed. The agent drives the browser and reads its errors from the shell, as `video.md` describes. To use the MCP server for the errors, add it in the Cursor dashboard with the command `node` and the argument `.claude/skills/verify/scripts/devtools-mcp.mjs`; a cloud agent uses the servers added there, not the ones on your computer.
3. If network access is restricted, allow the hosts the install downloads from: the npm registry, the Go module proxy, GitHub and the Playwright download host.

## Claude Code on the web

Set the environment's setup script to the install commands in `.cursor/environment.json`, preceded by `apt-get install -y ffmpeg postgresql` if the check reports either missing. Run `verify-setup.mjs --with-deps` there, so Chromium gets its system libraries.
