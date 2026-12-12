# sample-addon

The reference addon of zaentrum: the smallest addon that uses every seam the platform
offers, made to be copied. One Go binary serves its capability manifest
(`/.well-known/zaentrum-capability.json`), which declares a button in chino's `search.empty`
slot, a console, two CLI commands and a check, and beside it the manifest of version 2
(`/.well-known/zaentrum-capability-v2.json`), the same and what it adds to the apps
(`extends.chino`: a group in search, two sections on a title's page, two pages and a page for
one thing, the row and the page with a progress); its own API, `/api/hello` (no role), `/api/echo` (checks the caller's bearer
against `OIDC_ISSUER`) and the routes under `/api/apps/` its contributions read and act on, its
posters and `/api/apps/hello` (each checks the pass portal-api signs for a call for the apps,
against portal-api's keys); and the console in `web/`, a
federated React module the portal mounts in-page from `/embed/`. An admin installs it in the
portal's settings by its in-cluster address; the portal's proxy and the `zae` CLI call it, and
its console posts notices to the portal with the signed-in person's own bearer.
How a change is proposed and what a pull request has to pass is in the
[guide to contributing](https://github.com/zaentrum/.github/blob/main/CONTRIBUTING.md);
what may be built is in [building from the specification](https://github.com/zaentrum/zaentrum/blob/main/AGENTS.md).

## Build

```sh
(cd web && npm ci && npm run build)   # the console, into internal/api/web/embed
go build .
docker build -t sample-addon .        # distroless, on 8080
```

The console comes first: `//go:embed all:web` in `internal/api/api.go` embeds
`internal/api/web/embed`, which the web build writes. A checkout without it builds, from the
placeholder `.keep` alone, but serves no console, and the tests that ask for one fail. It needs Go 1.24
(`go.mod`) and Node (the workflow and the image use 20). `image.yml` passes `VERSION` and
builds for linux/amd64 and linux/arm64.

## Test

As `.github/workflows/ci.yml` runs them, in its job `test`:

```sh
(cd web && npm ci --no-audit --no-fund && npm run build)
test -z "$(gofmt -l .)"
go vet ./...
go test ./...
docker build -t sample-addon:ci .
```

The tests, in `internal/api/capability_test.go`, need nothing beyond the console's build and
skip nothing: every command the manifest declares is a route with its method; the public
paths answer 200 and `/api/echo` refuses a caller without a bearer with 401; and the
manifest's `ui` section is installable (a declared console is in the binary, every slot row
has a key, a slot, a label and a portal-relative link to this addon's console).
`internal/api/pass_19c5_test.go` checks the pass against a stand-in for portal-api's keys:
a pass for the sample is taken, one for another addon, one that ended, one of another
platform or of a key portal-api doesn't publish is refused, a replaced key is read again, a
key portal-api dropped is trusted no longer than five minutes, and a set that could not be
read is no set.
`internal/api/contributions_9_test.go` checks what the addon adds to the apps: the manifest
of version 2 is served beside the one of version 1, which names no version and no `extends`;
the section has every slot and template of schema 1, within its limits, each declared text
as it is written; every call it declares — each read, a row's read, each action and a
picture — is a route under `/api/apps/` that refuses a call without a pass of the sample's
and answers one with it; every read answers what its template names, and every picture is a
PNG two wide and three high; what a person keeps is theirs alone; a title's page is
recognised by its kind and TMDB id; the catalog's id a page hands over lapses an hour after
the page's last read; a read keeps nothing for anyone, and past the most people kept the one
seen longest ago is forgotten; and a page's icon is a name of the portal's palette, copied
into the test from zaentrum-portal's `src/lib/icons.tsx`.
`internal/api/progress_19c21_test.go` checks the progress (19.C21): the descriptor declares one
on the list's row and on the page for one thing and nowhere else, naming every value a progress
has, its states active, waiting and failed, and a word for each step in the status; each title
kept plays its state at the times the test sets on the sample's clock — a share known that
ends, a share not known, stalled, failed, a show partly there, nothing on its way — the same on
its row and its page, and kept again from the start.

## Run it

```sh
go run .                    # after the console's build: http://localhost:8080
(cd web && npm run dev)     # the console alone: http://localhost:5173, /api proxied to :8080
```

It reads `PORT` (default 8080), `ADDON_KEY` (default `sample`), `OIDC_ISSUER`,
`PORTAL_API_URL` (default `http://portal-api`, where the keys a pass is checked against are
read) and `PLATFORM_URL` (the platform's public address; without it a pass's issuer is not
checked).
`/healthz`, both manifests, `/api/health/system`, `/api/hello` and `/embed/` need nothing;
without `OIDC_ISSUER` a bearer sent to `/api/echo` gets 503; everything under `/api/apps/`
answers 401 without a pass portal-api signed. What a person kept is held in memory, by the
pass's subject, and a restart forgets it. Standalone the console has no
portal around it and no token: **call it** answers, **echo it** gets 401, and **Send Me a
Notice** says it works only inside the portal.

In a platform, such as the reference demo
([how it is deployed](https://github.com/zaentrum/zaentrum/blob/main/docs/reference-demo.md)),
the workload goes next to it with `kubectl apply -k deploy/` (set `OIDC_ISSUER` and the
namespace first) and an admin installs it by its address in the portal's settings:
[deploy/README.md](deploy/README.md). `zae discover --url <the platform's address>` then
lists `zae sample hello`.

## What the tests leave unchecked

- The console has no tests: `npm run build` type-checks and builds it, nothing runs it.
- No test mounts the console in the portal or holds `web/vite.embed.config.ts` against the
  portal's host; the install, the slot button, the tile and the notice are tried on a
  platform, by hand.
- `/api/echo` with a valid bearer: no test meets an issuer.
- The routes under `/api/apps/` with a pass of a real portal-api: the tests sign passes as
  portal-api does. No test here holds the section to portal-api's own rules or maps the answers
  with its code; that was done once, by hand, for the pull request that added the section,
  and is done again by hand when the section changes. No app draws a contribution yet.
- `deploy/` is neither applied nor validated by the workflow.
- The image is built for one platform on a pull request, not started; the two-platform
  build runs only in `image.yml`, on main and on a release tag.

## Before a pull request

`ci.yml` fails where `gofmt -l .` prints anything; `gofmt -w .` formats the code.
The organisation's shared check, the workflow's `neutrality` job, is the one
neutrality check.
