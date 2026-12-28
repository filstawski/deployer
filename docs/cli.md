# CLI reference

`deployer` manages previews on a Deployer server. Every command has `--help`
with examples. This page describes the concepts that span commands.

- [Interactive use](#interactive-use)
- [Connecting](#connecting)
- [Deploying](#deploying)
- [Updating a preview](#updating-a-preview)
- [Managing deployments](#managing-deployments)
- [Projects](#projects)
- [Tokens](#tokens)
- [Output, exit codes, and scripting](#output-exit-codes-and-scripting)
- [Guide for agents](#guide-for-agents)
- [Upgrading](#upgrading)
- [Server administration](#server-administration)

## Interactive use

Run `deployer` on its own to see all your previews and work with them:

![The dashboard: previews as branches of the server, with the selected one in detail](images/cli-dashboard.png)

| Key | Does |
| --- | --- |
| `↑` `↓` | Choose a preview |
| `enter` or `o` | Open it in the browser |
| `u` | Update it to the latest commit of its branch |
| `s` | Stop it, or start it again |
| `e` | Extend its lifetime |
| `l` | Show more of its output, or of its build |
| `c` | Copy its address |
| `x` | Destroy it, after asking |
| `n` | Deploy a new preview |
| `/` | Find a preview by name, branch, or project |
| `q` | Quit |

The dashboard follows what happens on the server, whoever does it. Before you are
connected to a server, `deployer` asks you to log in instead.

At a terminal, the other commands ask for what you leave out instead of failing:

| Command | Asks for |
| --- | --- |
| `deployer deploy` | A short form with the branch, name, and lifetime, filled in with suggestions: the current branch, a readable unused name, and the server's default lifetime. Press Enter to accept them. |
| `inspect`, `logs`, `open`, `stop`, `start`, `extend`, `destroy` | The deployment, picked from a list, when you give no name. `stop` only offers running ones, `start` stopped or failed ones. |
| `deployer extend` | How long, when `--by` is missing. |
| `deployer destroy` | Confirmation, unless you pass `--yes`. |
| `deployer login` | The server URL and the token. |
| `deployer init` | The port and health check path, pre-filled from the Dockerfile. Without a Dockerfile, the folder of static files to serve. |

Flags answer questions in advance, so `deployer deploy --ref main` only asks
for the name and lifetime, and `deployer deploy -y` asks nothing. In a form,
`shift+tab` goes back and `esc` cancels.

While a build runs, `l` shows more or less of its output, `o` opens the preview's
progress page, and `d` leaves it running and gives you the shell back. Ctrl+C
also stops waiting without stopping the build, and exits with
[code 4](#output-exit-codes-and-scripting). Come back to either with the command
that is shown, `deployer operation wait ID`.

Without a terminal, in scripts, CI, and with `--json`, the CLI never prompts; it
uses defaults or reports what is missing, as described below. Piped or redirected
output is plain text, and progress is one line per step.

| Variable | Effect |
| --- | --- |
| `NO_COLOR=1` | No colors |
| `DEPLOYER_THEME` | `dark` or `light` if the colors don't suit your background, `ansi` for your terminal's own 16 colors. Without it, the CLI asks the terminal. |
| `DEPLOYER_MOTION=off` | Nothing moves |

## Connecting

```sh
deployer login https://api.previews.example.com     # prompts for a token
deployer status                                     # server, version, and token
```

`login` checks the token against the server and saves the connection as a
*context* named after the host. Use `--name` to choose a name. With several
servers:

```sh
deployer context list
deployer context use staging
deployer list --context production     # one command against another server
deployer logout staging
```

Contexts live in `~/.config/deployer/config.json`, or `$XDG_CONFIG_HOME/deployer`;
on Windows, in `%APPDATA%\deployer\config.json`. Tokens are stored separately in
`tokens/NAME.token`, readable only by you: mode 600, or on Windows an access
list that allows only your account. Set `DEPLOYER_CONFIG_DIR` to use another
directory.

**Without saving anything**, for CI and agents, set both variables:

```sh
export DEPLOYER_URL=https://api.previews.example.com
export DEPLOYER_TOKEN=dpl_...            # or DEPLOYER_TOKEN_FILE=/path/to/token
```

These take precedence over saved contexts. Precedence, from highest:
`DEPLOYER_URL`, then `--context` or `DEPLOYER_CONTEXT`, then the current
context. Running as root on a Deployer server uses the local administrator token
when nothing else is set.

**Over SSH**, when the server's API is not public:

```sh
deployer login ssh://root@server.example.com
```

The CLI starts `ssh` for each command and forwards to the API's loopback port
(`--api-port`, default 7420). It never accepts unknown host keys, so connect
with `ssh` once first. Ports, keys, and aliases come from `~/.ssh/config`. ssh
runs without prompts, so a key with a passphrase must be loaded into your SSH
agent. On Windows, the CLI uses the OpenSSH client that comes with Windows; see
[installation](installation.md#without-a-public-api) for starting its agent.

## Deploying

```sh
deployer deploy                                  # current repository and branch
deployer deploy --ref design/a --name design-a   # pick the branch and the name
deployer deploy shop --ref main --ttl 3d         # name the project explicitly
deployer deploy --ref 7d63b83b6f7e029c4be79244204d87c9ef71a460
deployer deploy ./my-site                        # a folder on this computer
deployer deploy ./videos.zip                     # or a zip file
```

Inside a Git repository, `deploy` finds the project whose repository matches the
`origin` remote and registers one if there is none. It deploys the current
branch unless you pass `--ref`. The server fetches the branch from the Git host,
so the CLI warns when you have unpushed commits or uncommitted changes. To deploy
files that aren't pushed, [deploy the folder](#deploying-a-folder).

| Flag | Meaning |
| --- | --- |
| `-r, --ref` | Branch or full commit SHA. Default: the current branch. |
| `-y, --yes` | Skip the form at a terminal and use the defaults. |
| `-n, --name` | Preview name; the URL becomes `https://NAME.previews.example.com`. Default: generated from the project and branch, such as `shop-design-a-k7m2q`. |
| `--ttl` | Lifetime after the preview becomes ready, such as `4h` or `3d`. Default and maximum are server settings; see `deployer status`. |
| `-f, --follow` | Print the build output while waiting. |
| `-d, --detach` | Return as soon as the deployment is queued. |
| `--timeout` | How long to wait, default 30m. The deployment continues on the server if the wait ends. |
| `--idempotency-key` | Repeat a request safely; see [scripting](#retries-and-idempotency). |

Names must be unique among live deployments, and are released when a deployment
is destroyed. Each deploy creates a new deployment, even for the same branch. To
show new commits on an existing preview, [update](#updating-a-preview) it. At a
terminal, `deploy` offers that when the branch already has a preview.

What happens after `deploy`:

1. **queued**: the URL is reserved and shows a progress page. The deployment
   waits for a build slot.
2. **building**: the server fetches the exact commit and builds the image.
3. **starting**: the container starts, and Deployer waits for the health check.
4. **running**: visitors reach the app. The lifetime starts now.

If a step fails, the deployment ends **failed** and `deploy` prints the error
with a hint. `deployer inspect NAME` shows it later.

### Deploying a folder

With a folder, `deploy` uploads the files on this computer instead of building
what is pushed. It needs no Git and no connection to GitHub:

```sh
deployer deploy ./my-site
deployer deploy .                      # the current folder
deployer deploy shop ./dist --name demo
```

Write the folder as a path: `deployer deploy dist` means a project named `dist`.

**What it needs.** A folder with an `index.html`, or with one in `public`,
`site`, or `www`, is served as a website as it is. One with only videos, images,
and other documents gets [a page that shows them](#videos-and-other-files).
Anything else needs a [`deployer.yaml`](projects.md). If your site has to be built, build it and deploy
the result: `npm run build && deployer deploy ./dist`.

**What is uploaded.** Everything in the folder, except what these rules leave
out. With `source.static` in `deployer.yaml`, only that folder is uploaded.

- What `.gitignore` files exclude stays here, whether or not the folder is a
  repository. If Git ignores the folder you name, as it usually does `dist`, it
  is uploaded all the same.
- `node_modules`, `.git`, and `.env` files stay here, unless Git tracks them. The
  CLI says when it left out an `.env` file. `.env.example` is uploaded.
- Links that lead out of the folder are left out, with a warning.

A folder can hold 50,000 files and 10 GB, unless the server's administrator
[set another limit](installation.md#uploads). **Previews have no password**, so
anyone with the URL can see what you upload.

**The address.** At a terminal, the form suggests the folder's name, so
`./my-site` becomes `https://my-site.previews.example.com`, or `my-site-2` if
that is taken. `--name` sets it exactly. Without a terminal and without `--name`,
a random ending is added, as in `my-site-k7m2q`.

**The project.** A folder in a repository whose project is registered, or can be,
belongs to that project. Any other gets a project with its own name, created on
first use; for `dist`, `build`, `out`, and `public`, that is the name of the
folder around it. Name another one in front of the folder.

### Videos and other files

Files don't need a website around them. Pass a folder, a zip file, or a single
file:

```sh
deployer deploy ./videos.zip
deployer deploy ./renders --name launch-films --ttl 7d
deployer deploy ./film.mp4
```

If there is no `index.html`, the preview is a page that plays the videos and
audio, shows the images, and lists everything else, each with a download link.
It takes media, PDFs, office documents, text, and archives. Other files, such as
source code, stop the deploy, because they may not be meant to be public.

A **zip file** is treated like the folder it was made from: with an `index.html`
it is a website, and with a `deployer.yaml` a project. It isn't unpacked on this
computer. Files that macOS and Windows add, such as `.DS_Store`, are left out.
Zip files with a password can't be read.

Videos play in the browser if it knows their format; MP4 with H.264 works
everywhere. Deployer doesn't convert them.

### Large uploads

Files are sent in pieces of 32 MB. If the connection drops, the CLI keeps trying
for 10 minutes and goes on where it stopped. If it gives up, or you press Ctrl+C,
**run the same command again within 24 hours to continue the upload**. This works
as long as the files haven't changed.

Previews are temporary: with the default settings, they expire after 7 days at
most, and the server deletes their files a week later. Keep the originals.

## Updating a preview

After you push new commits, update the preview instead of deploying a new one.
It keeps its name, URL, and lifetime, so links you already shared keep working:

```sh
deployer update                          # the preview of the current branch
deployer update design-a                 # a preview by name
deployer update design-a --ref design/b  # move it to another branch
deployer update my-site                  # upload its folder again
deployer update my-site ./my-site        # from a folder or zip file you name
```

Without a name, `update` looks for the preview of the current branch, or of
`--ref`, in the repository's project, and for previews uploaded from the current
folder. When there are several, it asks which one at a terminal.

This computer remembers the folder or file of each preview it uploaded, so
`deployer update my-site` works from anywhere. On another computer, name the
folder. A folder can also replace the content of a preview that was deployed
from a branch, and `--ref` does the reverse.

- **A running preview keeps serving** while the new version builds. Its
  container is then replaced, which takes a few seconds; meanwhile visitors see
  the progress page, which reloads into the app.
- **If the new version fails** to build, start, or pass its health check, the
  previous version keeps running, and `update` reports the error with
  `PREVIEW still runs COMMIT`. The new version's output is at the end of
  `deployer logs NAME --build`. Only if the previous version can't be started
  again either does the preview end up failed.
- **Nothing to do:** if the branch still points at the running commit, or the
  folder hasn't changed, `update` says the preview is already up to date and
  doesn't rebuild.
- **Stopped and failed previews** are rebuilt and started, like a new deploy.
  A preview that failed its first build gets its lifetime once it works.
- **Files the app wrote** inside its container are not carried over to the new
  version.
- **The build log** (`deployer logs NAME --build`) shows the update's build from
  then on, even when the update finds nothing to rebuild or fails.

`update` takes `-d, --detach`, `-f, --follow`, and `--timeout`, like `deploy`.
With `--json`, it prints `{"deployment": {...}, "operation": {...}}`; the
operation's `result` has `previous_commit`, `commit`, and `changed`.

## Managing deployments

```sh
deployer list                     # live deployments
deployer list --project shop --all
deployer inspect design-a         # details, including the last error
deployer open design-a            # open in the browser
deployer logs design-a            # the app's output (last 200 lines; -n for more)
deployer logs design-a --build -f # follow a build in progress
```

Commands accept a deployment's name or its ID (`dep_...`). At a terminal, leave
the name out to pick from a list.

| Command | Effect |
| --- | --- |
| `deployer stop NAME` | Stops the container. Visitors see "This preview is offline". The lifetime keeps running. |
| `deployer start NAME` | Starts a stopped or failed deployment again from its built image, without rebuilding. |
| `deployer extend NAME --by 2d` | Adds time to the lifetime, up to the server's maximum measured from now. An expired deployment gets a new lifetime starting now; then `start` it. Before a deployment is ready, this lengthens the lifetime it will get. |
| `deployer destroy NAME` | Removes the container, network, image, and logs, and releases the name. Cancels a build in progress. Asks for confirmation; `--yes` skips it. |

`stop`, `start`, and `destroy` wait until they finish; `--detach` returns
immediately.

### Lifetime and cleanup

- A deployment **expires** when its lifetime ends. Its URL then answers
  "This preview has expired" (HTTP 410), and its container stops. Visits never
  extend a lifetime.
- Stopped, expired, and failed deployments keep their image and logs for the
  server's retention period (7 days by default), and are then destroyed
  automatically. `inspect` shows the time as *Removed*.
- After a server reboot, Deployer restarts deployments that were running. If an
  app's container stops on its own while the server is up, the deployment
  becomes failed with `CONTAINER_EXITED`. Check `logs`, then `start` it.

### Operations

`deploy`, `update`, `stop`, `start`, `destroy`, and `project verify` run as **operations**
on the server. An operation keeps running when the CLI exits or loses its
connection:

```sh
deployer deploy --detach --json | jq -r .operation.id
deployer operation wait op_8cf3q2m9xkwz    # wait again, from anywhere
deployer operation show op_8cf3q2m9xkwz
```

A deployment runs one operation at a time, except `destroy`, which cancels
whatever is in progress.

## Projects

A project groups the previews of a repository, or of folders you upload.
`deploy` creates projects automatically, so these commands are mostly for
inspection:

```sh
deployer project list
deployer project add shop --repo https://github.com/acme/shop
deployer project add my-site       # without a repository, for uploaded folders
deployer project verify shop       # can the server read the repository?
deployer project remove shop --yes # only once it has no live deployments
```

Repository URLs must be HTTPS. GitHub SSH remotes (`git@github.com:acme/shop.git`)
are converted to HTTPS automatically. Private GitHub repositories need the
[GitHub connection](github.md). Other private Git hosts are not supported yet.

`deployer init` and `deployer validate` work locally on `deployer.yaml`; see
[preparing a project](projects.md). For a site of plain files,
`deployer init --static public` names the folder to serve.

## Tokens

Tokens authenticate the CLI and the API. Only administrators manage them:

```sh
deployer token create laptop                    # deployer role, all projects, 90 days
deployer token create ci --project shop --ttl 30d
deployer token create dashboard --role viewer --ttl never
deployer token create bot --output bot.token    # write the secret to a new file
deployer token list
deployer token revoke tok_7d63b83b6f7e
```

The secret (`dpl_...`) is shown once. The server stores only its hash. Revoking
takes effect immediately.

| Role | Scopes | Can |
| --- | --- | --- |
| `deployer` | `server:read`, `projects:read`, `projects:write`, `deployments:read`, `deployments:write` | Register projects, deploy, and manage deployments. |
| `viewer` | `server:read`, `projects:read`, `deployments:read` | Read everything it has access to, including logs. |
| `admin` | `admin` | Everything, including tokens and GitHub setup. |

To connect the [Android app](android.md), `deployer pair` creates a token for
the phone and shows it as a QR code to scan. It takes the same `--role`,
`--project`, and `--ttl` options:

```sh
deployer pair                         # a token named phone
deployer pair tablet --role viewer
deployer pair --server https://api.previews.example.com   # when connected over SSH
```

`--project` limits a token to specific projects; repeat it for several. Such a
token cannot register new projects, so it fits CI jobs for one repository. You
can also pass `--scopes` with an explicit comma-separated list instead of a role.

## Output, exit codes, and scripting

Human-readable output goes to stdout. Progress, warnings, and errors go to stderr.
`--quiet` suppresses progress.

With `--json`, stdout carries exactly one JSON value:

- on success, the result: a deployment, a list, an operation, or for `deploy`
  `{"deployment": {...}, "operation": {...}}`;
- on failure, `{"error": {"code": "...", "message": "...", "hint": "..."}}`.

Times are UTC in RFC 3339 format. Field names match the [HTTP API](api.md).

| Exit code | Meaning |
| --- | --- |
| 0 | Success. |
| 1 | The request or operation failed, such as a failed build. |
| 2 | Invalid command line or input. |
| 3 | Not logged in, invalid token, or missing permission. |
| 4 | Stopped waiting; the operation continues. Use `operation wait`. |
| 5 | The deployment, project, or operation does not exist. |

### Retries and idempotency

`deploy`, `stop`, `start`, and `destroy` send an idempotency key, and the CLI
retries them automatically on network errors. To make retries across separate
invocations safe, choose the key yourself:

```sh
deployer deploy --ref main --idempotency-key "ci-$CI_PIPELINE_ID" --json
```

Repeating the command with the same key returns the original deployment instead
of creating another one. Reusing a key for a different request fails with
`IDEMPOTENCY_CONFLICT`. Keys are kept for 7 days.

### Shell completion

Completion fills in commands, flags, deployment and project names, files and
folders once you type `./`, and your pushed branches for `--ref`. Names come from
the server, so you need to be logged in.

**zsh**, the default on macOS:

```sh
echo 'source <(deployer completion zsh)' >> ~/.zshrc
```

If zsh completion isn't enabled yet, add `autoload -Uz compinit && compinit`
above that line. Frameworks such as Oh My Zsh already do this.

**bash**, common on Linux servers, needs the `bash-completion` package
(`apt install bash-completion`):

```sh
deployer completion bash > /etc/bash_completion.d/deployer    # for all users, as root
echo 'source <(deployer completion bash)' >> ~/.bashrc          # or just for you
```

**fish**: `deployer completion fish > ~/.config/fish/completions/deployer.fish`

**PowerShell**, on Windows, adds it to your profile:

```powershell
if (-not (Test-Path $PROFILE)) { New-Item -ItemType File -Path $PROFILE -Force | Out-Null }
Add-Content $PROFILE 'deployer completion powershell | Out-String | Invoke-Expression'
```

Windows PowerShell 5.1 doesn't run profile scripts by default. If a new window
says running scripts is disabled, allow your own:
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`. PowerShell 7 already does.

Open a new terminal afterwards. On macOS and Linux, `echo $SHELL` shows which
shell you use.

## Guide for agents

`deployer skill` prints a guide written for AI coding agents, matching this
version of the CLI. A topic prints one part of it:

| Command | Contents |
| --- | --- |
| `deployer skill` | The workflow: checking access, preparing a project, deploying, managing previews |
| `deployer skill recipes` | `deployer.yaml`, and Dockerfile templates for common stacks |
| `deployer skill commands` | Every command, its flags, and its JSON output |
| `deployer skill troubleshooting` | What each error code means and how to fix it |
| `deployer skill concepts` | Lifecycle, states, limits, and access |

With `--json`, it prints `{"topic": "...", "content": "..."}`. The same files
install as an agent skill with `npx skills add filstawski/deployer`; see the
[guide for AI agents](agents.md).

## Upgrading

```sh
deployer upgrade            # replace this CLI with the latest release
deployer upgrade --check    # only report whether a newer release exists
deployer upgrade --version v0.3.0
```

Downloads are verified against the release's checksums before anything is
replaced. On Windows, the running `deployer.exe` is moved aside to
`deployer.exe.old`, which the next command removes. On a Deployer server, `deployer upgrade` upgrades the whole server; it
runs as root and is the same as `deployer server upgrade`.

## Server administration

These commands run as root on the server; see [installation](installation.md).

| Command | Effect |
| --- | --- |
| `deployer server install --domain D [--tls-cert F --tls-key F]` | Install and start Deployer. |
| `deployer server upgrade [--version V]` | Upgrade to the latest release, with database backup and rollback. Same as `deployer upgrade` on the server. |
| `deployer server uninstall [--purge] --yes` | Remove Deployer and every preview. |

All three accept `--dry-run`. `deployerd`, the controller, has a recovery command
for lost administrator tokens:
`deployerd token create NAME --output FILE`.
