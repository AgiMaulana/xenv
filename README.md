# xenv

AI optimized secret reader and redactor.

`xenv` lets AI agents and coding tools discover which secrets exist in your environment — key names and existence checks — without ever exposing their values.

- **Redacted reads** — lists every variable with values replaced by `<redacted>`, from the process environment or a secret file, and reports which source was read
- **Safe existence checks** — reports `<available>` or `<not-exist>` instead of the value
- **JSON output** — machine-friendly output for AI agents (`--json` / `-j`)
- **Environment or file source** — reads from the process environment by default; point at a file with `--input` / `-i`
- **Safe exports** — derives a shell `export` command from a secret without printing the value to an interactive terminal
- **Process injection** — injects secrets directly into a child process's environment without writing to stdout or the parent shell
- **CI sync** — pushes keys to a CI variable store (Codemagic, or any service via a per-key hook command) without printing the values

## Recommended `AGENT.md` instruction

Add the following instruction to your project's `AGENT.md` (or equivalent agent instructions file) to help AI coding agents handle project configuration and secrets safely:

```md
## Environment variables and secrets

Use `xenv` whenever you need to check or use project-managed environment variables or secrets. Do not read `.env` files, secret files, shell history, or secret stores directly when `xenv` can provide the required information.

- Use `xenv check --json KEY` to verify whether a key exists.
- Use `xenv read --json` to discover available keys. Treat all returned values as redacted and never attempt to recover or guess them.
- When a secret must be supplied to a command, use `xenv inject KEY -- COMMAND`; inject passes the secret directly into the child process's environment without exposing it to stdout or the terminal
- When a secret must be remapped into a different variable name, use `xenv export` with `eval` as documented by `xenv`; do not print, log, copy, or otherwise expose the generated command
- When a secret set must be pushed to a CI variable store, use `xenv sync` with the target details the user provides; sync sends values only to the target and never prints them. Ask the user before pushing.
- Never include secret values in chat responses, logs, patches, commits, screenshots, or test output.
- Prefer existence checks and redacted output over retrieving secret values.
- Ask the user before creating, changing, rotating, deleting, or otherwise modifying secret state.
- Do not bypass `xenv` if it is unavailable or fails. Stop and explain the failure, unless the user explicitly authorizes another method.
- Normal runtime environment variables explicitly provided by the current process may be used directly when appropriate; this policy applies to project-managed configuration and secrets.
```

This instruction provides agent guidance; it is not an access-control boundary. Use `xenv`'s permissions and redaction behavior as the enforcement layer.

## Agent skill

If your coding agent supports skills (for example Claude Code), you can install the bundled skill instead of — or alongside — the `AGENT.md` instruction above. The skill teaches the agent the full `xenv` workflow (discover, check, inject, export) and loads on demand when a task involves environment variables or secrets.

Copy [`skills/xenv`](./skills/xenv) into your agent's skills directory (for example `~/.claude/skills/xenv` or `.claude/skills/xenv`).

The two approaches are complementary: keep a short always-on rule in `AGENT.md` so the secret-handling policy always applies, and let the skill carry the detailed workflow.

## Installation

One-line install (downloads the latest release, verifies its signature and installs to `/usr/local/bin`):

```bash
curl -fsSL https://raw.githubusercontent.com/AgiMaulana/xenv/main/install.sh | sh
```

Install a specific version:

```bash
curl -fsSL https://raw.githubusercontent.com/AgiMaulana/xenv/main/install.sh | sh -s -- v0.0.1
```

Install somewhere else (no sudo needed):

```bash
XENV_INSTALL_DIR="$HOME/.local/bin" sh -c "$(curl -fsSL https://raw.githubusercontent.com/AgiMaulana/xenv/main/install.sh)"
```

> The installer verifies each binary with [cosign](https://github.com/sigstore/cosign) keyless signing when cosign is available; otherwise it skips verification with a warning.

Or with Go:

```bash
go install github.com/AgiMaulana/xenv@latest
```

## Updating

Once installed, update to the latest release:

```bash
xenv update
```

Or pin a specific version:

```bash
xenv update --version v0.0.1
```

Check the current version:

```bash
xenv version
```

Or build from source:

```bash
go install github.com/AgiMaulana/xenv@latest
```

Or clone and build:

```bash
git clone https://github.com/AgiMaulana/xenv
cd xenv
go build -ldflags "-X xenv/cmd.version=$(git describe --tags --always)" -o xenv .
```


## Usage

By default `xenv` reads from the process environment. Pass `--input` / `-i` to read from a secret file instead.

Secrets into a child process — no stdout exposure:

```bash
xenv inject API_KEY -- sh -c 'curl -H "Authorization: Bearer $API_KEY" https://api.example.com'

xenv inject GITHUB_TOKEN AWS_ACCESS_KEY_ID -- ./deploy.sh
```

The child shell expands `$API_KEY`, not your interactive shell. Wrapping the command in `sh -c '...'` is what makes that work: without it, your shell expands `$API_KEY` before `xenv` runs and the value is empty.

The `--` separator is optional when the command has no flags:

```bash
xenv inject API_KEY printenv API_KEY
```

Secrets exist only in the child process's environment. When the command exits, they are gone:

```bash
xenv inject API_KEY -- ./deploy.sh
echo $API_KEY   # (empty — not in the parent shell)
```

If a requested key is not found, `inject` fails before executing the command:

```bash
xenv inject MISSING_KEY -- echo should-not-run
# Error: key "MISSING_KEY" not found in any source
```

List all keys, with values redacted:

```bash
xenv read
```

Check whether a specific key exists:

```bash
xenv check DATABASE_URL                      # from the process environment
xenv -i .env.production check DATABASE_URL   # from a secret file
```

Use JSON output for AI-friendly results. The `source` field tells you exactly what was read — the literal `"environment"`, or the path of the secret file:

```bash
xenv read --json
# {"keys":{"API_KEY":"<redacted>","DATABASE_URL":"<redacted>"},"source":"environment"}

xenv -i .env.production read --json
# {"keys":{"API_KEY":"<redacted>","DATABASE_URL":"<redacted>"},"source":".env.production"}

xenv check DATABASE_URL --json
# {"exists":true,"key":"DATABASE_URL","source":"environment","state":"available"}
```

Use a custom secret file:

```bash
xenv -i .env.production read
```

If the given file does not exist, `xenv` warns on stderr and falls back to the process environment. The fallback is never silent: JSON output names the source it actually read, and plain `read` prints a `source:` note to stderr.

Export a secret into another environment variable. The command refuses to print the generated command when stdout is an interactive terminal, so use it with `eval`:

```bash
eval "$(xenv export --derive DATABASE_URL --key APP_DATABASE_URL)"
```

With a custom secret file:

```bash
eval "$(xenv -i .env.production export -d DATABASE_URL -k APP_DATABASE_URL)"
```

The export value is shell-quoted by `xenv`; avoid logging or otherwise exposing the command substitution output.

### Exit codes

`check` exits with code `1` when the key does not exist, so it can be used directly in shell scripts.
`inject` exits with code `1` when a requested key is not found or the command cannot be executed.
`sync` exits with code `1` when a requested key is not found, the target is misconfigured, or the push fails.

### Syncing secrets to a CI variable store

`sync` resolves keys from the xenv sources and pushes them into a CI variable store. Values travel only through request bodies and child environments — output names keys and statuses, never values.

Codemagic — creates the variable group if needed, then bulk-imports the variables. The API token comes from `CODEMAGIC_API_TOKEN`, or from the sources with `--token-key` so the token itself can live in the secret file:

```bash
xenv sync API_KEY DATABASE_URL -i .env --target codemagic \
    --app-id 60a0b1c2d3e4f56789abcdef --group deploy

# Sync every key from the file, renamed with a prefix:
xenv sync -i .env --target codemagic --group deploy --prefix NDK_

# Token stored in the secret file:
xenv sync -i .env --target codemagic --group deploy --token-key CODEMAGIC_TOKEN
```

Variables are marked secure by default; pass `--secure=false` to change that.

Any other store — the `hook` target runs a shell command once per key with the key in `XENV_KEY` and the value in `XENV_VALUE`:

```bash
xenv sync -i .env --target hook \
    --command 'codemagic-cli var set --app "$CM_APP_ID" --group deploy "$XENV_KEY" "$XENV_VALUE"'
```

Preview what would be pushed without pushing:

```bash
xenv sync -i .env --target codemagic --app-id ... --group deploy --dry-run
```

With no `KEY` arguments, `sync` pushes every key from the secret file given with `-i`. It refuses to run with no keys and no `-i` file, since that would push the whole process environment.

## Secret file format

A simple `KEY=VALUE` format. Blank lines and `#` comments are ignored:

```env
# Database
DATABASE_URL=postgres://localhost:5432/app
API_KEY=super-secret-value
```
