# AGENTS.md

Working notes for agents (AI or human) touching this repository.

## Repository layout

- `api/` - Go backend (gin), serves the REST API and embeds the built frontend at compile time.
- `web/` - React frontend (Vite), embedded into the Go binary via `//go:embed`.
- `api/frontend/webdist/` - embedded frontend copy; only a `.gitkeep` is tracked, the real content is copied in by the build.
- `test/rig/` - committed test rig: LDAP seed, rig configs, capture scripts (used by the Makefile).
- `test-evidence/` - gitignored *output* dir for rig runs (screenshots, captured API JSON). Never commit it.

## Building and testing

Everything runs through the Makefile in containers - the host needs only
`docker` and `make`. Go/Node never run on the host. If the environment
defines `http(s)_proxy`, those values are passed into the containers
(otherwise containers use their own network, e.g. direct egress).

```shell
make build          # web build -> webdist copy -> go build (output: ./gnt-cc)
make test           # go test + vitest
make lint           # go vet + tsc + eslint + stylelint
make release        # goreleaser snapshot (what CI builds)
```

Build order matters: `web/build` must exist before the Go build embeds it.
The asset layout (`static/js`, `static/css`) is deliberate - the Go server
serves `/static` from the embedded FS; do not let a bundler change it.
The entry chunk name will differ between bundlers (`main.*.js` vs
`index-*.js`); that's fine, the layout is what the server depends on.

goreleaser execs hooks **without a shell** (go-shellwords + direct exec):
one command per hook line, no `&&`, no pipes. This has broken CI before.

`api/docs/` (swaggo) is committed, so a fresh checkout builds without
running `swag init` - regenerate only after changing swagger annotations
(release builds do it via a goreleaser hook).

### Dev loop

Two terminals:

```shell
cd api && GNT_CC_CONFIG=<config> go run main.go   # API on :8000; developmentMode serves no frontend
cd web && npm start                               # Vite dev server on :5173, /api proxied to :8000
```

### Go tests

- `go vet` is strict under Go 1.27+ (unkeyed struct literals in tests fail
  the build) - fix code, don't relax vet.
- `auth/` LDAP integration tests run only with the rig:
  `make test-ldap-up && make test-api-net`. Without the container they
  skip silently. The rig uses osixia/openldap v2 (note: it ignores the
  classic `LDAP_ADMIN_PASSWORD`/`LDAP_DOMAIN` env vars; the Makefile
  recipe sets the deterministic `OPENLDAP_BOOTSTRAP_*` equivalents,
  fixed SSHA hashes, port 389 via `OPENLDAP_URLS`, and applies
  `test/rig/ldap-acl.ldif` — the image defaults hide `memberUid` from
  user-bound searches, which breaks the group filter).
- `config.SetForTesting()` exists solely for tests to inject config.

### Web tests

vitest + jsdom + msw 2 (was Jest + CRA). One test file:
`src/components/InstanceActions/InstanceActions.test.tsx`.

## Test rig (Ganeti backend + UI)

The virtual Ganeti cluster is a published image, not built locally:
`ghcr.io/sipgate/ganeti-docker:latest` (repo: https://github.com/sipgate/ganeti-docker).
5 nodes, 8 instances, RAPI on :5080 (`gnt-cc`/`gnt-cc`, self-signed cert).

```shell
make test-vcluster-up   # backend
make test-app-up        # gnt-cc built from the current tree, rig config
make test-ui-up         # nginx TLS front + headless Chromium (CDP :9222)
make test-ui-capture    # screenshots -> test-evidence/ui/
make test-baseline      # API JSON capture -> test-evidence/api-baseline.json
make test-rig-down      # tear everything down
```

Rig traps (all encoded in the Makefile, kept here so failures make sense):

- The vcluster RAPI cert is self-signed → `rapiConfig.skipCertificateVerify: true`.
- The app must `bind: 0.0.0.0` inside the container network.
- The JWT cookie is `Secure` → browsers need the nginx TLS front, not plain HTTP.
- `publicUrl` must match the browser origin or the gin CORS middleware 403s.
- Headless Chromium caches aggressively: captures clear cache and cookies
  first, and the browser may need a moment after `test-ui-up` before the
  first capture succeeds.

API regression comparison: captured JSON vs a previous capture; live fields
(`memoryFree`, job timestamps, statistics) drift between runs - compare
those by shape, everything else byte-for-byte.

## Conventions

- Commits: short lowercase imperative subject, prose body only when there
  is more to it than the subject. 
- Never commit `web/build/` or `api/frontend/webdist/` content (gitignored
  except the `.gitkeep`), and nothing from `test-evidence/`.
- Toolchain sync points: `api/go.mod` ↔ `.github/workflows/build.yml`;
  `web/package.json` engines ↔ CI `setup-node`; `Makefile` Go/Node image
  tags ↔ those versions. Keep all in sync.
- goreleaser hooks: one command per line, no shell features.
