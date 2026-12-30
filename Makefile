# gnt-cc build and test rig.
# All Go/Node work runs in containers; the host needs only docker + make.
# Proxy mode (see AGENTS.md): http(s)_proxy from the environment is passed
# through to containers on every network-touching target.

SHELL      := /bin/bash
GO_IMG     ?= golang:1.27.5-trixie
NODE_IMG   ?= node:24-trixie-slim
VCLUSTER_IMG ?= ghcr.io/sipgate/ganeti-docker:latest
LDAP_IMG   ?= osixia/openldap:latest
GOMOD      := gntcc-gomod
GOCACHE    := gntcc-gocache
NPMCACHE   := gntcc-npm-cache
NET        := gntcc-net
UID_GID    := $$(id -u):$$(id -g)

# Containers run as the host user (-u). Docker creates named volumes
# root-owned on first use, which would break the -u runs — so an init
# container chowns them to the host user first. With no proxy vars set,
# containers get no proxy env at all (direct egress).
DOCKER_ENV := $(if $(http_proxy)$(https_proxy),-e http_proxy=$$http_proxy -e https_proxy=$$https_proxy,)
VOL_INIT   := docker run --rm -v $(GOMOD):/go/pkg/mod -v $(GOCACHE):/go/.cache/go-build -v $(NPMCACHE):/npm alpine chown -R $(UID_GID) /go/pkg/mod /go/.cache/go-build /npm
GO_RUN      := docker run --rm -u $(UID_GID) -e HOME=/go $(DOCKER_ENV) -v $(CURDIR):/repo -w /repo -v $(GOMOD):/go/pkg/mod -v $(GOCACHE):/go/.cache/go-build -e GOFLAGS=-buildvcs=false $(GO_IMG)
GO_RUN_ROOT := docker run --rm $(DOCKER_ENV) -v $(CURDIR):/repo -w /repo -v $(GOMOD):/go/pkg/mod -e GOFLAGS=-buildvcs=false $(GO_IMG)
NODE_RUN    := docker run --rm -u $(UID_GID) $(DOCKER_ENV) -v $(CURDIR)/web:/repo -w /repo -v $(NPMCACHE):/npm $(NODE_IMG)

.DEFAULT_GOAL := build

.PHONY: build build-web build-api release
build: build-web build-api ## build frontend, then the Go binary with it embedded

build-web: ## npm ci + vite build -> web/build
	$(VOL_INIT)
	$(NODE_RUN) bash -c "npm ci && npm run build"

build-api: ## go build the binary (embeds web/build via frontend/webdist)
	$(VOL_INIT)
	$(GO_RUN) bash -c "cd api && rm -rf frontend/webdist && cp -r ../web/build frontend/webdist && touch frontend/webdist/.gitkeep 2>/dev/null; go build -o ../gnt-cc ."

release: ## goreleaser snapshot build (what CI runs)
	$(GO_RUN_ROOT) bash -c "cd api && go install github.com/goreleaser/goreleaser/v2@latest && goreleaser build --snapshot --clean"

.PHONY: test test-api test-web lint
test: test-api test-web ## run all tests (API tests skip LDAP cases without the rig)

test-api: ## go test ./... (LDAP integration tests need: make test-ldap-up)
	$(VOL_INIT)
	$(GO_RUN) bash -c "cd api && go test ./..."

test-web: ## vitest
	$(VOL_INIT)
	$(NODE_RUN) bash -c "npm ci --prefer-offline && npm run test"

lint: ## go vet + eslint + stylelint + tsc
	$(VOL_INIT)
	$(GO_RUN) bash -c "cd api && go vet ./..."
	$(NODE_RUN) bash -c "npx tsc --noEmit && npm run lint"

.PHONY: test-ldap-up test-ldap-down
test-ldap-up: ## start seeded OpenLDAP for the auth integration tests
	docker network create $(NET) 2>/dev/null || true
	$(eval LDAP_SSHA := $(shell docker run --rm --entrypoint /bin/sh $(LDAP_IMG) -c 'slappasswd -h {SSHA} -s adminpw'))
	docker run -d --name gntcc-openldap --network $(NET) \
	  -e OPENLDAP_BOOTSTRAP_ORGANIZATION="gnt-cc test" \
	  -e OPENLDAP_BOOTSTRAP_SUFFIX="dc=domain,dc=org" \
	  -e OPENLDAP_BOOTSTRAP_DATA_ROOT_DN="cn=admin,dc=domain,dc=org" \
	  -e OPENLDAP_BOOTSTRAP_DATA_ADMIN=true \
	  -e OPENLDAP_BOOTSTRAP_DATA_ADMIN_DN="cn=admin,dc=domain,dc=org" \
	  -e OPENLDAP_BOOTSTRAP_DATA_ADMIN_PASSWORD_HASHED="$(LDAP_SSHA)" \
	  -e OPENLDAP_BOOTSTRAP_CONFIG_ROOT_DN="cn=admin,cn=config" \
	  -e OPENLDAP_BOOTSTRAP_CONFIG_ROOT_PASSWORD_HASHED="$(LDAP_SSHA)" \
	  -e OPENLDAP_URLS="ldap://:389 ldapi:///" \
	  $(LDAP_IMG) >/dev/null
	@n=0; until docker exec gntcc-openldap ldapwhoami -x -H ldap://localhost:389 \
	  -D "cn=admin,dc=domain,dc=org" -w adminpw >/dev/null 2>&1; do \
	  n=$$((n+1)); [ $$n -gt 60 ] && { echo "LDAP not ready after 60s" >&2; exit 1; }; sleep 1; done
	docker cp test/rig/ldap-seed.ldif gntcc-openldap:/seed.ldif
	docker cp test/rig/ldap-acl.ldif gntcc-openldap:/acl.ldif
	docker exec gntcc-openldap ldapadd -x -H ldap://localhost:389 \
	  -D "cn=admin,dc=domain,dc=org" -w adminpw -f /seed.ldif
	docker exec gntcc-openldap ldapmodify -x -H ldap://localhost:389 \
	  -D "cn=admin,cn=config" -w adminpw -f /acl.ldif
	@echo "LDAP rig up: gntcc-openldap:389 (verify with: make test-api-net)"

test-ldap-down:
	docker rm -f gntcc-openldap

# The Go test container must share the docker network to resolve
# gntcc-openldap / gnt-vcluster by name.
.PHONY: test-api-net
test-api-net: ## go test with rig network access (LDAP/vcluster by name); integration tests skip when rig containers aren't running
	$(VOL_INIT)
	docker network create $(NET) 2>/dev/null || true
	docker run --rm -u $(UID_GID) -e HOME=/go $(DOCKER_ENV) --network $(NET) -v $(CURDIR):/repo -w /repo/api \
	  -v $(GOMOD):/go/pkg/mod -v $(GOCACHE):/go/.cache/go-build -e GOFLAGS=-buildvcs=false $(GO_IMG) \
	  bash -c "go test ./..."

.PHONY: test-vcluster-up test-vcluster-down
test-vcluster-up: ## start the virtual Ganeti cluster (RAPI gnt-cc:gnt-cc on :5080)
	docker network create $(NET) 2>/dev/null || true
	docker run -d --name gnt-vcluster --network $(NET) --cap-add=NET_ADMIN $(VCLUSTER_IMG) >/dev/null
	@echo "waiting for RAPI..."
	@until docker run --rm --network $(NET) curlimages/curl -sk \
	  -u gnt-cc:gnt-cc https://gnt-vcluster:5080/2/info >/dev/null 2>&1; do sleep 5; done
	@echo "vcluster up: 5 nodes, 8 instances, RAPI on gnt-vcluster:5080"

test-vcluster-down:
	docker rm -f gnt-vcluster

.PHONY: test-app-up test-app-down
test-app-up: build-api ## build + run gnt-cc on the rig network (config: test/rig/baseline-config.yaml)
	docker network create $(NET) 2>/dev/null || true
	docker rm -f gntcc-app 2>/dev/null || true
	docker run -d --name gntcc-app --network $(NET) -v $(CURDIR)/gnt-cc:/app/gnt-cc \
	  -v $(CURDIR)/test/rig/baseline-config.yaml:/app/config.yaml -w /app $(GO_IMG) ./gnt-cc >/dev/null
	@echo "app up on $(NET) as gntcc-app:8000 (plain HTTP; cookies need the TLS front: make test-ui-up)"

test-app-down:
	docker rm -f gntcc-app

.PHONY: test-ui-up test-ui-down test-ui-capture
test-ui-up: ## TLS front (nginx) + headless Chromium for UI capture
	@test -f test/rig/certs/cert.pem || { \
	  mkdir -p test/rig/certs && openssl req -x509 -nodes -newkey rsa:2048 \
	  -keyout test/rig/certs/key.pem -out test/rig/certs/cert.pem -days 2 \
	  -subj "/CN=gntcc-proxy"; }
	docker rm -f gntcc-proxy 2>/dev/null || true
	docker run -d --name gntcc-proxy --network $(NET) \
	  -v $(CURDIR)/test/rig/certs:/etc/nginx/certs:ro \
	  -v $(CURDIR)/test/rig/nginx-ui.conf:/etc/nginx/conf.d/default.conf:ro \
	  nginx:alpine >/dev/null
	docker rm -f gntcc-browser 2>/dev/null || true
	docker run -d --name gntcc-browser --network $(NET) --shm-size=1g \
	  --security-opt seccomp=unconfined -p 127.0.0.1:9222:9222 \
	  zenika/alpine-chrome:115 --remote-debugging-port=9222 \
	  --remote-debugging-address=0.0.0.0 --no-sandbox --disable-gpu --headless \
	  --ignore-certificate-errors about:blank >/dev/null
	@echo "UI rig up: https://gntcc-proxy:8443 (CDP on localhost:9222)"

test-ui-down:
	docker rm -f gntcc-proxy gntcc-browser

test-ui-capture: ## capture login/dashboard/instances screenshots into test-evidence/ui/
	mkdir -p test-evidence/ui
	docker run --rm --network $(NET) $(DOCKER_ENV) -v $(CURDIR):/repo -w /repo \
	  -e CDP_URL=http://gntcc-browser:9222 -e TARGET_URL=https://gntcc-proxy:8443 \
	  -e OUT_DIR=/repo/test-evidence/ui $(NODE_IMG) bash /repo/test/rig/capture-ui.sh

.PHONY: test-baseline test-rig-down
test-baseline: ## capture current API responses to test-evidence/api-baseline.json
	bash test/rig/capture-baseline.sh

test-rig-down: ## tear the whole rig down
	docker rm -f gntcc-app gntcc-proxy gntcc-browser gnt-vcluster gntcc-openldap 2>/dev/null || true
	docker network rm $(NET) 2>/dev/null || true

help: ## list targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'
