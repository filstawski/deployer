<h1 align="center">
  <img src="brand/images/banner.svg" alt="Deployer: a branch, a URL, an end date." width="100%">
</h1>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#everyday-commands">Commands</a> ·
  <a href="#the-project-recipe">Project recipe</a> ·
  <a href="docs/android.md">Android app</a> ·
  <a href="#documentation">Documentation</a> ·
  <a href="ROADMAP.md">Roadmap</a>
</p>

Self-hosted preview environments for Git branches. Give it a branch, get a URL,
and it cleans up after itself.

```console
$ deployer deploy
Project   shop  https://github.com/acme/shop.git
Branch    design/a
Name      shop-design-a
Lifetime  3 days
Deploying design/a as shop-design-a → https://shop-design-a.previews.example.com
✓ Building design/a @ 7d63b83b6f7e 41s
✓ Starting and waiting for /health to respond 3s
╭─ ✓ shop-design-a is live ───────────────────────╮
│ https://shop-design-a.previews.example.com      │
│                                                 │
│ Ref      design/a @ 7d63b83b6f7e                │
│ Project  shop                                   │
│ Expires  2026-10-15 14:05 (in 3d)               │
╰─────────────────────────────────────────────────╯
```

<table>
  <tr>
    <td align="center" valign="top" width="25%">
      <picture><source media="(prefers-color-scheme: dark)" srcset="brand/states/building-on-dark.svg"><img src="brand/states/building.svg" alt="" width="80"></picture><br>
      <strong>Building</strong><br>
      The URL already works and shows a&nbsp;progress page.
    </td>
    <td align="center" valign="top" width="25%">
      <picture><source media="(prefers-color-scheme: dark)" srcset="brand/states/running-on-dark.svg"><img src="brand/states/running.svg" alt="" width="80"></picture><br>
      <strong>Live</strong><br>
      Visitors see the app. Its lifetime has started.
    </td>
    <td align="center" valign="top" width="25%">
      <picture><source media="(prefers-color-scheme: dark)" srcset="brand/states/ending-on-dark.svg"><img src="brand/states/ending.svg" alt="" width="80"></picture><br>
      <strong>Nearly over</strong><br>
      <code>deployer extend</code> keeps it longer.
    </td>
    <td align="center" valign="top" width="25%">
      <picture><source media="(prefers-color-scheme: dark)" srcset="brand/states/expired-on-dark.svg"><img src="brand/states/expired.svg" alt="" width="80"></picture><br>
      <strong>Expired</strong><br>
      The app stops. A&nbsp;week later, the preview is removed.
    </td>
  </tr>
</table>

Deployer runs on one Linux server with Docker. Each deployment is built from an
exact commit, runs in its own container and private network, gets its own HTTPS
hostname, and expires after a lifetime you choose. It is built for developers
sharing feature previews and design variants, and for AI agents that need a
predictable, scriptable way to put a branch online.

- **One command.** `deployer deploy` in a repository asks which branch, what
  name, and for how long, with sensible answers already filled in. The project is
  registered on first use. Every question also has a flag, for scripts.
- **Folders too.** `deployer deploy ./my-site` uploads a folder from your
  computer as it is. It needs no Git, and for plain HTML nothing else either.
- **Large files.** `deployer deploy ./videos.zip` puts gigabytes of video behind a
  link, on a page that plays them. An interrupted upload continues where it stopped.
- **Links that last.** After you push, `deployer update` rebuilds the preview
  at the same URL. The old version serves until the new one is built, and stays
  if the new one fails.
- **Isolated.** Every preview has its own container, network, and resource limits.
  Previews cannot reach each other.
- **Temporary by default.** Lifetimes start when the app is ready. Expired
  previews stop, and are removed a week later.
- **Friendly for visitors.** While a preview builds, its URL shows a progress page
  that opens the app once it is ready. Stopped, expired, and failed previews say
  so.
- **Friendly for agents.** Every command has `--json` output and stable exit codes
  and error codes, and accepts idempotency keys for safe retries. An
  [agent skill](docs/agents.md#install-the-skill) teaches coding agents the
  workflow: `npx skills add filstawski/deployer`.
- **Private repositories.** A GitHub App reads only the repositories you
  select, using short-lived, read-only tokens.
- **On your phone.** The [Android app](docs/android.md) deploys branches and
  manages previews, follows their logs, and notifies you when one is ready,
  fails, or is about to expire. `deployer pair` connects it with a QR code.

## How it works

```text
 deployer CLI ──HTTPS──▶ nginx ──▶ deployerd (API, builds, lifecycle) ──▶ Docker
                                        │ routes
 Visitor ────────HTTPS──▶ nginx ──▶ gateway ──▶ preview container (private network)
```

The `deployerd` controller fetches the commit, builds the image with BuildKit,
starts the container, and waits for its health check. A small gateway
container routes `<name>.<your-domain>` to the right preview and serves the
status pages. Your existing nginx terminates TLS for both. See
[architecture](docs/architecture.md) for details.

## Quick start

You need a Linux server with Docker Engine 28+, Buildx, Git, and nginx; a domain
whose wildcard DNS record points at the server; and a wildcard TLS certificate.
[Installation](docs/installation.md) covers each step.

**1. Install the server.** As root on the server:

```sh
curl -fsSL https://github.com/filstawski/deployer/releases/latest/download/install.sh | sh -s -- server \
  --domain previews.example.com \
  --tls-cert /etc/letsencrypt/live/previews.example.com/fullchain.pem \
  --tls-key  /etc/letsencrypt/live/previews.example.com/privkey.pem
```

Then create a token for your laptop, still on the server:

```sh
deployer token create laptop
```

**2. Install the CLI and log in.** On your Mac or Linux machine:

```sh
curl -fsSL https://github.com/filstawski/deployer/releases/latest/download/install.sh | sh
deployer login https://api.previews.example.com    # paste the token
```

On Windows, in PowerShell:

```powershell
irm https://github.com/filstawski/deployer/releases/latest/download/install.ps1 | iex
deployer login https://api.previews.example.com
```

**3. Deploy.** In a repository that has a Dockerfile, or a folder of plain HTML
files:

```sh
deployer init        # writes deployer.yaml; commit and push it
deployer deploy
```

![A deployment in the terminal: the answers, the build as a branch, and the live preview at its end](docs/images/cli-deploy.png)

After you push more commits, `deployer update` brings the same preview up to date.

Private GitHub repositories need a one-time [GitHub connection](docs/github.md).

Without a repository, deploy the folder itself. One with an `index.html` needs no
preparation:

```sh
deployer deploy ./my-site      # https://my-site.previews.example.com
deployer deploy ./videos.zip   # a page that plays the videos in it
```

## Everyday commands

| Command | What it does |
| --- | --- |
| `deployer` | See all previews, and open, update, stop, extend, or destroy them |
| `deployer deploy [--ref BRANCH] [--name NAME] [--ttl 3d]` | Deploy a branch as a new preview |
| `deployer deploy ./FOLDER` | Deploy a folder, a zip file, or a video from this computer as a new preview |
| `deployer update [NAME]` | Rebuild a preview after you push or change its folder, keeping its URL |
| `deployer list` | List previews with their state, expiry, and URL |
| `deployer inspect NAME` | Show one preview, including why it failed |
| `deployer logs NAME [--build]` | Show the app's output, or the build log |
| `deployer stop NAME` / `start NAME` | Take a preview offline and bring it back |
| `deployer extend NAME --by 2d` | Keep a preview longer |
| `deployer destroy NAME` | Remove a preview now |
| `deployer upgrade` | Upgrade the CLI, or the whole server when run on it |

Every command accepts `--json`. Run `deployer --help` for the full list, or see
the [CLI reference](docs/cli.md).

## The project recipe

A project needs a Dockerfile and a `deployer.yaml` at the repository root:

```yaml
version: 1
source:
  dockerfile: Dockerfile
  context: .
http:
  port: 3000              # the app listens on 0.0.0.0:3000 in the container
  healthcheck:
    path: /health         # a status below 400 means ready
    timeout: 90s
environment:
  NODE_ENV: production
```

Plain HTML files need no Dockerfile. Name their folder, and Deployer serves it:

```yaml
version: 1
source:
  static: public
```

An app receives `PORT`, `DEPLOYER_URL`, `DEPLOYER_REF`, `DEPLOYER_COMMIT`, and
`DEPLOYER_DEPLOYMENT_ID`. [Preparing a project](docs/projects.md) has examples
for Node.js, static sites, and monorepos.

## Documentation

- [Installation](docs/installation.md): server setup, DNS and TLS, upgrades, and removal
- [Preparing a project](docs/projects.md): `deployer.yaml`, Dockerfiles, and health checks
- [CLI reference](docs/cli.md): every command, output formats, and exit codes
- [Android app](docs/android.md): managing previews from a phone
- [Private GitHub repositories](docs/github.md)
- [Guide for AI agents](docs/agents.md): the agent skill, JSON output, and error codes
- [HTTP API](docs/api.md)
- [Architecture](docs/architecture.md): components, lifecycle, and security model
- [Development](docs/development.md): building, testing, and releasing Deployer
- [Terminal interface](docs/terminal-ui.md): how the CLI looks and moves, and its components
- [Roadmap](ROADMAP.md) and [design notes](docs/design.md)
- [Brand](brand/README.md): the logo, icons, and colors, and how to use them

## Limitations

Deployer is young. It currently supports:

- one public HTTP service per preview, built from a Dockerfile, or a folder of
  static files (no Compose, no prebuilt images yet);
- public HTTPS Git repositories, private ones on GitHub, and files uploaded
  from your computer, up to 10 GB at a time unless the server allows more;
- plain environment variables (no secret store yet), and no outbound network
  access from apps at runtime unless the server enables it;
- one server.

Previews are isolated with containers, which suits your own team's code. It is
not a sandbox for untrusted code.
