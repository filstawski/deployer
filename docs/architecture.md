# Architecture

Deployer is two binaries and a few Docker resources on one Linux server.

```text
                       ┌──────────────────────── server ────────────────────────┐
 deployer CLI ─HTTPS─▶ │ nginx ─▶ deployerd ─────────────▶ Docker Engine       │
 (laptop, CI, agent)   │  :443    API :7420       docker CLI   │                │
                       │          SQLite                       ├─ builder (BuildKit)
                       │          dispatcher, reconciler       │                │
                       │             │ route snapshots,        │                │
                       │             ▼ health checks           │                │
 visitor ─────HTTPS──▶ │ nginx ─▶ gateway container ──────────▶ preview containers
                       │  :443    :8080 (control :7421)   one private network each
                       └────────────────────────────────────────────────────────┘
```

| Component | Role | Privileges |
| --- | --- | --- |
| `deployer` | The CLI. Calls the API; holds no state besides saved logins. | The user's token. |
| `deployerd serve` | The controller: API, database, operations, builds, lifecycle. Runs as the `deployer` user under systemd. | Docker socket, which is root-equivalent. |
| Gateway | `deployerd gateway` in a container. Routes visitors to previews and serves status pages. | No Docker access and no database. A control token, and membership in each preview's network. |
| Builder | A dedicated BuildKit container (`docker buildx`), limited to 2 CPUs and 2 GiB. | Builds images; never runs them. |
| Previews | One container per deployment, on its own internal network. For a static site, it is the gateway's image running `deployerd static`, with the site's folder mounted read-only. | Resource limits, reduced capabilities, no egress by default. |
| nginx | Terminates TLS for `*.domain` and `api.domain`. Already present on the host. | — |

## Code layout

```text
cmd/deployer, cmd/deployerd   Thin entry points
internal/domain               Shared types, error codes, validation: the API contract
internal/config               server.yaml and deployer.yaml
internal/store                SQLite persistence and migrations
internal/controller           Deployment lifecycle: actions, operation handlers, reconciliation
internal/operations           Durable operation dispatcher
internal/container            Runtime interface; docker/ implements it with the Docker CLI
internal/gateway              Preview routing, status pages, control API and client
internal/static               The file server inside static sites' containers
internal/git, internal/github Source fetching and the GitHub App
internal/bundle               Files sent from a computer: choosing, reading zip files, packing, and unpacking
internal/api, internal/client HTTP API server and typed client
internal/cli                  The deployer command
internal/termui               Its terminal components: forms, progress, cards, the emblem
internal/install              Server install, upgrade, and uninstall
internal/daemon               Wires the controller and gateway processes together
internal/fakes, testenv       Test doubles and an in-process server for tests
```

Packages depend downward: `cli` uses `client` and `domain` but never `store`, so
the CLI binary contains no server code.

## A deployment's life

| From | Event | To |
| --- | --- | --- |
| (new) | `deploy` | `queued` |
| `queued` | a build slot frees up | `building` |
| `building` | image built | `starting` |
| `starting` | health check passes | `running` |
| `queued`, `building`, `starting` | any step fails | `failed` |
| `running` | `stop` | `stopped` |
| `running` | `update`: new version built | `starting`, then back to `running` |
| `stopped`, `failed` | `update` | `building` |
| `stopped`, `failed` (with an image) | `start` | `starting` |
| `running` | the container exits on its own | `failed` |
| `running`, `stopped`, `starting` | the lifetime ends | `expired` |
| `expired` | `extend` | `stopped` |
| any | `destroy`, or the retention period ends | `destroyed` |

0. **Upload**, only for files from a computer. The CLI announces their size, for
   which the controller reserves disk space, and sends an archive in pieces of
   32 MB. The controller unpacks and fingerprints it under `uploads/` in the state
   directory, and deletes each piece once it was read, so an upload never takes
   twice its size. Deploying it claims it for that one operation. Its folder is
   deleted once the operation is over, or 24 hours after the last piece.
1. **Admission.** `POST /v1/deployments` checks capacity, reserves the name,
   inserts the deployment, and queues a `deployment.create` operation, all in
   one transaction. The controller publishes routes, so the URL shows a progress
   page immediately.
2. **Build.** A handler waits for a build slot, fetches the exact commit into a
   fresh directory with an isolated Git configuration, or uses the files of the
   upload, loads `deployer.yaml`, and builds the image. The commit, or the
   fingerprint of the upload, and the image ID are recorded as soon as they are
   known. For `source.static`, no image is built. The files are linked into
   `sites/` in the state directory, which takes no time and no space, and
   `site:VERSION` stands for the image. Docker never copies them, and no code from
   the repository runs. From here on, a static site is a preview like any other.
3. **Start.** The handler creates the deployment's internal network, attaches the
   gateway to it, and creates and starts the container with resource limits and
   the injected environment.
4. **Health check.** The controller asks the gateway to probe the app. Only the
   gateway can reach preview networks. On the first success, `ready_at`,
   `expires_at`, and `purge_at` are set, and the route switches to the app.
5. **Expiry.** The gateway itself refuses traffic after `expires_at`, so expiry
   holds even if the controller is down. The reconciler then stops the container.
6. **Purge.** At `purge_at`, which is the retention period after expiry or
   failure, the reconciler queues a `destroy`, which removes the container,
   network, images, and logs.

**Updates** (`deployment.update`) build the new commit without touching the
running version, whose fields stay on the deployment until the switch. Before
switching, the handler records a checkpoint on the operation with both versions.
It then records the new version, replaces the container, and waits for the
health check. If that fails, it notes the failure in the checkpoint, records the
previous version again, and starts it; the operation fails with the reason while
the deployment stays `running`. A retry after an interruption resumes from the
checkpoint, so it finishes either the switch or the return. The image that is no
longer recorded is removed once the outcome is final.

## Operations

Anything that touches Docker or Git runs as an **operation**: a row in the
`operations` table, executed by the dispatcher.

- **Durable.** Operations survive client disconnects and controller restarts.
  On startup, operations left `running` are requeued. Handlers resume from
  recorded progress: the pinned commit is fetched again, and a recorded image is
  not rebuilt. After three interruptions, an operation fails with `INTERRUPTED`.
- **Ordered per deployment.** Different deployments' operations run
  concurrently. Each deployment's run one at a time, in order, while holding
  that deployment's lock. Builds also share a semaphore (`build_concurrency`),
  and the dispatcher has enough slots that queued builds can't hold up other
  operations.
- **Cancellable.** `destroy` cancels a deployment's queued operations and the
  running one's context, so a wrong branch can be abandoned mid-build.
- **Bounded.** Every operation has a deadline. Builds also have their own
  timeout.
- **Consistent.** A failure hook updates the deployment before the operation is
  marked finished, so a client that sees the operation end also sees its
  outcome.

The reconciler runs every 5 seconds. It skips deployments with pending
operations, and handles each of the others under that deployment's lock, after
reading it again, so it never acts on a stale view. It expires and purges deployments, stops
containers that should not be running, fails deployments whose operation ended
without an outcome, and republishes the gateway's routes, which heals a
restarted gateway. Its first pass after startup restarts deployments that should
be running, which covers host reboots. Preview containers have no Docker restart
policy, because the controller decides what runs.

## Persistence

SQLite in WAL mode, at `/var/lib/deployer/state.db`, with one connection, which
serializes access. Migrations are numbered and recorded in `PRAGMA user_version`;
a binary refuses to open a database newer than it understands.

| Table | Contents |
| --- | --- |
| `projects` | Name and canonical HTTPS repository URL, empty for projects that only hold uploads |
| `uploads` | Uploads: project, size, how much has arrived, fingerprint, and the operation that uses them |
| `deployments` | State, source, ref, commit, image, recipe settings, lease times, last error |
| `operations` | Kind, status, request parameters, attempts, deadline, result or error |
| `tokens` | Name, SHA-256 hash of the secret, scopes, project grants, expiry, revocation |
| `idempotency_keys` | Token, key, request hash, and resulting resource, kept for 7 days |
| `events` | Audit log of who created, changed, and revoked what, kept for 90 days |

Deployment names are unique among live deployments, enforced by a partial unique
index, and are released on destroy.

## The gateway

The controller pushes the complete route table (`PUT /routes`) after every state
change and on every reconciliation. Each route has a host, a state, an optional
upstream, a health path, and an expiry. The gateway keeps the table in memory,
so preview traffic never touches the database.

For each request, the gateway looks up the `Host` header:

- running and not expired: reverse proxy to the container, keeping `Host` and
  setting `X-Forwarded-For`, `-Host`, and `-Proto`, plus
  `X-Robots-Tag: noindex, nofollow`. WebSockets and streaming work; long-lived
  connections end at expiry.
- otherwise: a status page for browser navigations, and a small JSON body with
  the same status code for everything else, so API calls never receive a
  misleading HTML 200. While a preview is being prepared, its page polls
  `/_deployer/status`. Other pages check when someone returns to the tab or
  presses "Check again". A page shows a new state in place, and reloads the
  original URL once the app is ready. Pages load nothing from outside.

`/_deployer/` is reserved on every preview host. Until it receives its first
route table, the gateway answers 503 for every host.

## Security model

- **Management access** requires a bearer token. Secrets are 256-bit random
  values; only their SHA-256 hashes are stored. Scopes limit actions, and
  project grants limit which projects a token sees. Resources a token may not see
  answer 404 rather than 403.
- **The API listens on loopback** and is published through nginx with TLS and
  rate limiting, or reached through SSH. The client refuses plain HTTP to
  non-loopback hosts and never follows redirects, so tokens cannot leak to
  another host.
- **Repository content is untrusted input.** Recipe paths cannot escape the
  checkout. Git runs without hooks, credential helpers, or redirects, over HTTPS
  only. `.git` is removed before building. GitHub tokens go to Git through a
  repository-scoped HTTP header in the environment, never in arguments, URLs,
  files, or the build context. A static site serves only its folder: names
  starting with a dot are left out, and links leading out of it are not
  followed.
- **Uploads are untrusted too.** They need the `deployments:write` scope for the
  project. An archive is unpacked into a folder of its own, and never beyond
  the number and size of the files that were announced, so a small archive can't
  fill the disk. Paths and links that lead out of the folder, hard links, and
  devices are refused. At most 20 uploads wait to be deployed at a time, and
  512 MB of the disk stay free.
- **Previews are isolated from each other.** Each has its own internal network
  without a host address, shared only with the gateway. Containers have no
  published ports, resource limits, reduced capabilities, and
  `no-new-privileges`.
- **Ownership labels.** Deployer modifies only Docker resources labeled with its
  installation ID, and never runs a global prune.
- **Not a sandbox.** Containers share the host kernel, and the controller has
  Docker access, which is root-equivalent. Deploy code you trust.
