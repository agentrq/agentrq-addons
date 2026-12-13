# AgentRQ Pro

[AgentRQ](https://github.com/agentrq/agentrq) with its paid add-ons built in:
one server, and the `agentrq-pro` image. Each add-on is a feature an admin
turns on from the admin config page.

| Add-on | What it does |
|---|---|
| [Webhooks](webhook/README.md) | Sends a workspace's events to endpoints it registers, signed as Standard Webhooks signs them. |
| [Projects](projects/README.md) | A team's projects and issues: milestones, links, sub-issues and blockers, worked on by its agents' tasks. |

## Running it

The `agentrq-pro` image runs as AgentRQ's own does, with the same settings
(AgentRQ's [DOCKER.md](https://github.com/agentrq/agentrq/blob/main/DOCKER.md)):

```sh
mkdir -p _storage && chmod 0777 _storage
docker run -d --name agentrq --restart unless-stopped \
  -p 2026:2026 --env-file .env -v ./_storage:/_storage \
  agentrq/agentrq-pro:latest
```

Each add-on is off until an admin turns it on, in its block on the admin
config page, and takes effect at the next start. It runs without a license
key for noncommercial use; a commercial key goes in the same block, or in
`AGENTRQ_ADDONS_<ADD-ON>_LICENSE_KEY` before the first start.

## AgentRQ

`agentrq/` is [agentrq/agentrq](https://github.com/agentrq/agentrq) as a
pinned git submodule: the add-ons build against that agentrq release. Never
edit it here: change agentrq, then move the pin in a pull request.

```sh
git submodule update --init
```

## Building

Each add-on registers itself with AgentRQ's public `backend/addon` package,
as AgentRQ's [docs/ADDONS.md](https://github.com/agentrq/agentrq/blob/main/docs/ADDONS.md)
describes. `scripts/link.sh` builds every add-on here into the submodule:

```sh
(cd agentrq/frontend && npm ci)
sh scripts/link.sh
go test ./...                       # the add-ons' Go tests
npm test                            # their web tests
(cd agentrq/frontend && npm run build)
go build -o agentrq-server github.com/agentrq/agentrq/backend/cmd/server
```

The server is built from this module, so the add-ons resolve here. The
`Dockerfile` does the same and makes the `agentrq-pro` image, which every
merge to `main` publishes (see [Releases](#releases)). `go.mod` names the server as a `tool`, so `go.sum` keeps
every module it needs; tidy with `go mod tidy -e`, since AgentRQ's own tests
import mocks it generates and the submodule does not hold.

### License keys

A commercial license is a key: a JWT signed with the add-ons' Ed25519
private key, which Contextual, Inc. holds, and which each add-on's own
checker verifies against the public key it embeds. It names the server's
host and the add-ons it covers. To issue one:

```sh
go run ./scripts/sign-license -key agentrq-pro-license.key \
  -server agentrq.example.com -addons webhook,projects -days 365 -subject "Acme"
```

An add-on is a top folder: Go files at its top register it,
`frontend/index.js`, if any, is its web part, and `qa/*.spec.js`, if any,
its end-to-end checks. Coverage stays at 100%, for Go and for the web tests.

### End-to-end checks

They run on AgentRQ's own Playwright rig (`agentrq/qa`), against the server
built above, with the add-ons they walk turned on (`qa/playwright.config.js`):

```sh
(cd agentrq/qa && npm ci && npx playwright install chromium)
agentrq/qa/node_modules/.bin/playwright test -c qa/playwright.config.js
```

## Releases

Every change merged to `main` is released as the `agentrq-pro` image
(`release.yml`). Pro has a version of its own: each release bumps its patch,
or the part a merged pull request's `minor` or `major` label names, from
v0.1.0. The image is tagged `v<version>-<agentrq commit>`, the short sha of
the agentrq release the submodule pins (`agentrq-pro:v0.1.0-0302e84` is Pro
v0.1.0 on agentrq v0.24.0), and `latest` moves to it. The release's notes
and the image's labels name the agentrq version too.

- **`main` only pins an agentrq release.** The `agentrq pin is a release`
  check fails a pull request pinning anything else. One that needs an
  agentrq change not yet released waits on that release, then pins it.
- **agentrq's releases are followed** (`follow-agentrq.yml`): once agentrq
  publishes one, a pull request moves the pin to it and is merged when its
  checks pass, which releases the next patch. When a check fails it stays
  open, and nothing ships on that release until the add-ons are fixed on its
  branch. A daily run catches a release it missed.
- It needs the `AGENTRQ_PRO_BOT_TOKEN` secret, here and in agentrq: a
  fine-grained token with contents and pull requests write on this
  repository. A pull request the workflow's own token opens runs no checks.

## License keys

A commercial license is a key: a JWT signed with the add-ons' Ed25519
private key, which Contextual, Inc. holds, and which each add-on's own
checker verifies against the public key it embeds. It names the server's
host and the add-ons it covers. To issue one:

```sh
go run ./scripts/sign-license -key agentrq-pro-license.key \
  -server agentrq.example.com -addons webhook -days 365 -subject "Acme"
```

An add-on is a top folder: Go files at its top register it, and
`frontend/index.js`, if any, is its web part. Coverage stays at 100%, for
Go and for the web tests.

## Releases

Every change merged to `main` is released as the `agentrq-pro` image
(`release.yml`). Its version is the agentrq release the submodule pins and
the add-ons' revision on it: `v0.24.0-1` is the first release on agentrq
v0.24.0, `v0.24.0-2` the next. The image is tagged `0.24.0-2`, and `0.24.0`,
`0.24` and `latest` move to the newest.

- **`main` only pins an agentrq release.** The `agentrq pin is a release`
  check fails a pull request pinning anything else. One that needs an
  agentrq change not yet released waits on that release, then pins it.
- **agentrq's releases are followed** (`follow-agentrq.yml`): once agentrq
  publishes one, a pull request moves the pin to it and is merged when its
  checks pass, which releases `vX.Y.Z-1`. When a check fails it stays open,
  and nothing ships on that release until the add-ons are fixed on its
  branch. A daily run catches a release it missed.
- It needs the `AGENTRQ_PRO_BOT_TOKEN` secret, here and in agentrq: a
  fine-grained token with contents and pull requests write on this
  repository. A pull request the workflow's own token opens runs no checks.

## License

Licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE.md):
free for any noncommercial purpose. For commercial use, email
hi@agentrq.com with the subject "Commercial License for <add-on> Add-on".

AgentRQ itself, in `agentrq/`, stays under its own license.

Required Notice: Copyright Contextual, Inc. (http://agentrq.com)
