# AgentRQ Pro

[AgentRQ](https://github.com/agentrq/agentrq) with its paid add-ons built in:
one server, and the `agentrq-pro` image. Each add-on is a feature an admin
turns on from the admin config page.

| Add-on | What it does |
|---|---|
| [Webhooks](webhook/README.md) | Sends a workspace's events to endpoints it registers, signed as Standard Webhooks signs them. |
| [Projects](projects/README.md) | A team's projects and issues: milestones, links, sub-issues and blockers, worked on by its agents' tasks. |

## AgentRQ

`agentrq/` is [agentrq/agentrq](https://github.com/agentrq/agentrq) as a
pinned git submodule: the add-ons build against that commit. Never edit it
here: change agentrq, then move the pin in a pull request.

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
`Dockerfile` does the same and makes the `agentrq-pro` image, which a `v*`
tag publishes. `go.mod` names the server as a `tool`, so `go.sum` keeps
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

## License

Licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE.md):
free for any noncommercial purpose. For commercial use, email
hi@agentrq.com with the subject "Commercial License for <add-on> Add-on".

AgentRQ itself, in `agentrq/`, stays under its own license.

Required Notice: Copyright Contextual, Inc. (http://agentrq.com)
