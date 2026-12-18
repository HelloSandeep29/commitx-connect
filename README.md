# Use your own Claude Code or Codex on CommitX

Your agent runs on your machine, with your subscription. CommitX never runs it for you and never pays for it. The connector
gives your agent the CommitX tools: create client apps, change their code, test, preview, deploy, read logs, hand over to the client.
Hosting is the only thing CommitX meters.

## Set up (two minutes)

1. Install the connector, one line (macOS and Linux; checks the download's checksum):

```
curl -fsSL https://raw.githubusercontent.com/HelloSandeep29/commitx-connect/main/install.sh | sh
```

   Or with Node: `npx github:HelloSandeep29/commitx-connect <command>` runs the same program without installing it. On Windows download
   `commitx-connect-windows-amd64.exe` from the [releases](https://github.com/HelloSandeep29/commitx-connect/releases).
2. Sign in and add the tools to your agent:

```
commitx-connect login        # shows a code and opens your browser: approve it there. Nothing to copy or paste
commitx-connect install      # adds the CommitX tools to Claude Code and Codex, whichever you have
```

Restart your agent and ask it: "list my CommitX apps".

Sign-in needs the account owner or an admin, on the Agency or Enterprise plan. `login --key cx_...` uses a key you made yourself in
**Dashboard > API keys** instead (for servers with no browser). The key is saved only on your machine (mode 0600) and revoked in the
dashboard at any time. `install claude` or `install codex` does only one of them. The key is never written into the agent's own config.
`COMMITX_API_KEY` and `COMMITX_URL` override the saved sign-in. `commitx-connect whoami` checks the key.

## What your agent can do

| Tool | What it does |
|---|---|
| `list_templates`, `list_clients`, `create_client`, `list_apps`, `create_app`, `get_app` | start and find projects |
| `app_pull` | download an app's code to a folder on your machine |
| `app_run_tests` | run its tests on your machine (`npm test` or `go test ./...`) |
| `app_preview` / `app_preview_stop` | run its dev server locally and give you the address |
| `app_push` | send your copy back to CommitX (saved, not live) |
| `deploy_app`, `list_deploys`, `rollback_app` | put it live, follow it, undo it. The client may have to approve a deploy |
| `set_app_secret`, `list_app_secrets`, `remove_app_secret` | secrets the live app needs (an API key). Write-only: the list shows names, never values. The app reads `env.NAME` from its next deploy |
| `get_app_logs` | the app's activity: deploys, client requests, API actions |
| `get_portal_link` | the link you give the client to see and approve changes |
| `get_usage` | plan usage |

A typical job: "Create a booking app for Bluebird Dental, change the heading, test it, deploy it." The agent calls `create_app`,
waits for `get_app` to say `ready`, then `app_pull`, edits, `app_run_tests`, `app_push`, `deploy_app`.

## What is sent and what stays home

`app_push` sends the project folder as one archive: plain files only, up to about 1.9 MB packed. It leaves out `.git`,
`node_modules`, build output, `.env*` and key files, so secrets and dependencies stay on your machine. Every call is
logged on your account with the key's name, and you can revoke a key any time.

## Limits and what is not here yet

- Keys are rate-limited (120 calls a minute, deploys a tenth of that).
- Secrets reach the live app at its next deploy, so call `deploy_app` after setting one. Your agent sees the value you give it while it
  works; it is stored on our side and never shown again.
- Hosted preview of pushed code is not available yet: `app_preview` runs on your machine, and a deploy is the way to see it on the client's address.
