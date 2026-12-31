# The one place for pinned tool versions: init and CI install exactly these.
# LIGHTHOUSE_VERSION is read from .lighthouse-version; the npm tools
# (prettier, markdownlint-cli2) are pinned in package.json and package-lock.json.
# Every release archive is verified against the SHA-256 below before it is
# extracted. A version bump also updates that tool's four digests: read them from
# the release's SHA256SUMS or `gh api repos/<owner>/<repo>/releases/tags/<tag> --jq '.assets[].digest'`.
LIGHTHOUSE_VERSION := $(shell cat .lighthouse-version)
RUFF_VERSION := 0.17.3
LYCHEE_VERSION := 0.24.2
GOLANGCI_LINT_VERSION := 2.16.0
TARGETS := x86_64-unknown-linux-gnu aarch64-unknown-linux-gnu aarch64-apple-darwin x86_64-apple-darwin
LIGHTHOUSE_SHA256_x86_64-unknown-linux-gnu := 14c04d2129f1163e2a9bcb345b765689d08512c281b63932cc4ba06473359cf4
LIGHTHOUSE_SHA256_aarch64-unknown-linux-gnu := cf840d663d1cdb7e23343e3ef645297449a8e666aeff30724f12194d37fa3ba0
LIGHTHOUSE_SHA256_aarch64-apple-darwin := 08fa24530b31bda05052f351da9ee47fc4772d73bdd41f3f4d4bf36153a61fb5
LIGHTHOUSE_SHA256_x86_64-apple-darwin := 49ea32897b1a260849ef426d1949f3580afe43f8ccbbf26a2d765a8393667165
RUFF_SHA256_x86_64-unknown-linux-gnu := 2b0890f5a55900af741f133918c2656919bbf18c2ab7741b4ca8403a90e647a9
RUFF_SHA256_aarch64-unknown-linux-gnu := 3f4639152c0e42bb5938e6c23d53d527a38f3133e000102934518f90529fa299
RUFF_SHA256_aarch64-apple-darwin := 118f7121aa838785672bf612487f755a89108bb5f44e0f3df96c5967a72614f9
RUFF_SHA256_x86_64-apple-darwin := 17f95b1bee24d70de62ffe5beec7f71bb541c7e3d147a1c3d84f7cd6525f6fdf
LYCHEE_SHA256_x86_64-unknown-linux-gnu := 1f4e0ef7f6554a6ed33dd7ac144fb2e1bbed98598e7af973042fc5cd43951c9a
LYCHEE_SHA256_aarch64-unknown-linux-gnu := 91a7bd65685da41b90ccb9bc867a3d649a7818042dae04ff405e55a25bddee4c
LYCHEE_SHA256_aarch64-apple-darwin := c9d3740ea2d891854d37116c9fba840f37b6e7c89d330e7db84ac333631c4977
LYCHEE_SHA256_x86_64-apple-darwin := 887503a9cff667d322b8d0892b40bf49976eb9507af8483220a3706cdad55978
GOLANGCI_LINT_SHA256_x86_64-unknown-linux-gnu := 9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
GOLANGCI_LINT_SHA256_aarch64-unknown-linux-gnu := 528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066
GOLANGCI_LINT_SHA256_aarch64-apple-darwin := 8f3104e0d219eab74e020263cc3b7a19f5b8868bbf4778ccce2eaaa86bfe5bcf
GOLANGCI_LINT_SHA256_x86_64-apple-darwin := 7710ab59de86192b35ec8426689c2f872a76ee4bd9bb32d1b5250a46bcdbe073
# Where install-lighthouse and install-lint-tools put executables (<prefix>/bin).
PREFIX ?= $(HOME)/.local
export PATH := $(CURDIR)/node_modules/.bin:$(PREFIX)/bin:$(PATH)

# fetch-release(TOOL,url,archive): sets $$target and $$platform (the host as a
# Rust triple and as GOOS-GOARCH), downloads the archive into a fresh $$work,
# and checks it against TOOL's pinned digest for $$target.
# The caller extracts and places the result, and $$work is removed on exit.
define fetch-release
case "$$(uname -s)-$$(uname -m)" in \
	Linux-x86_64) target=x86_64-unknown-linux-gnu platform=linux-amd64 ;; \
	Linux-aarch64|Linux-arm64) target=aarch64-unknown-linux-gnu platform=linux-arm64 ;; \
	Darwin-arm64) target=aarch64-apple-darwin platform=darwin-arm64 ;; \
	Darwin-x86_64) target=x86_64-apple-darwin platform=darwin-amd64 ;; \
	*) echo "$(1) has no release for $$(uname -s)-$$(uname -m)" >&2; exit 1 ;; \
esac; \
$(foreach t,$(TARGETS),test "$$target" != $(t) || sha=$($(1)_SHA256_$(t)); )\
work="$$(mktemp -d)"; \
trap 'rm -rf "$$work"' EXIT; \
curl -fsSL -o "$$work/archive.tar.gz" $(2) && \
echo "$$sha  $$work/archive.tar.gz" | shasum -a 256 -c - && \
mkdir -p "$$work/out"
endef

# Measured on the coverage runner after the JIT removal; the next rebuild may
# change this baseline only with measured coverage evidence.
coverage-min ?= 83.7
benchmark-level ?= standard
benchmark-rounds ?= 6
benchstat ?= golang.org/x/perf/cmd/benchstat@v0.0.0-20261009192801-be2c69fb417e
fuzz-parallel ?= 4
GOIMPORTS ?= goimports
-include .env

ifeq ($(benchmark-level),quick)
benchmark-time := 100ms
else ifeq ($(benchmark-level),standard)
benchmark-time := 300ms
else ifeq ($(benchmark-level),deep)
benchmark-time := 1s
else
$(error invalid benchmark-level '$(benchmark-level)'; use quick, standard, or deep)
endif

PROJECT = $(shell basename -s .git $(shell git config --get remote.origin.url))

.PHONY: init install-hooks install-tools install-lighthouse install-lint-tools install-modules generate build clean tidy update clean-sum clean-cache sync check check-generated test test-windows coverage coverage-check benchmark benchmark-diff lighthouse lint fmt vet doc fuzz
all: lint test build

init:
	@$(MAKE) install-hooks
	@$(MAKE) install-tools
	@$(MAKE) install-modules
	@$(MAKE) install-lighthouse
	@$(MAKE) install-lint-tools

install-hooks:
	@git config core.hooksPath .githooks

install-tools:
	@go install golang.org/x/tools/cmd/godoc@latest
	@go install tool

# Lighthouse keeps its plugins next to the real executable, so the archive goes
# to <prefix>/lib/lighthouse/<version>/ and bin/lighthouse links to it.
install-lighthouse:
	@$(call fetch-release,LIGHTHOUSE,https://github.com/siyul-park/lighthouse/releases/download/v$(LIGHTHOUSE_VERSION)/lighthouse-$(LIGHTHOUSE_VERSION)-$$target.tar.gz) && \
	home="$(PREFIX)/lib/lighthouse/$(LIGHTHOUSE_VERSION)" && \
	rm -rf "$$home" && mkdir -p "$$home" "$(PREFIX)/bin" && \
	tar -xzf "$$work/archive.tar.gz" -C "$$home" --strip-components=1 && \
	ln -sf "$$home/lighthouse" "$(PREFIX)/bin/lighthouse"

# ruff, lychee and golangci-lint are single executables from release archives
# for the host OS and arch (ubuntu-24.04 marks the system Python externally
# managed, so no pip).
# npm ci --include=dev installs the lockfile's tools even under NODE_ENV=production.
install-lint-tools:
	@npm ci --include=dev
	@$(call fetch-release,RUFF,https://github.com/astral-sh/ruff/releases/download/$(RUFF_VERSION)/ruff-$$target.tar.gz) && \
	tar -xzf "$$work/archive.tar.gz" -C "$$work/out" && \
	mkdir -p $(PREFIX)/bin && \
	install "$$(find "$$work/out" -name ruff -type f | head -n 1)" $(PREFIX)/bin/ruff
	@$(call fetch-release,LYCHEE,https://github.com/lycheeverse/lychee/releases/download/lychee-v$(LYCHEE_VERSION)/lychee-$$target.tar.gz) && \
	tar -xzf "$$work/archive.tar.gz" -C "$$work/out" && \
	mkdir -p $(PREFIX)/bin && \
	install "$$(find "$$work/out" -name lychee -type f | head -n 1)" $(PREFIX)/bin/lychee
	@$(call fetch-release,GOLANGCI_LINT,https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION)/golangci-lint-$(GOLANGCI_LINT_VERSION)-$$platform.tar.gz) && \
	tar -xzf "$$work/archive.tar.gz" -C "$$work/out" && \
	mkdir -p $(PREFIX)/bin && \
	install "$$(find "$$work/out" -name golangci-lint -type f | head -n 1)" $(PREFIX)/bin/golangci-lint

# go/mod-tidy runs offline in Lighthouse's sandbox: `go mod tidy -diff` caches
# the whole module graph of each module, the test dependencies of dependencies
# included, and fails when a module is not tidy.
install-modules:
	@go install -v ./...
	@go mod tidy -diff && cd benchmarks && go mod tidy -diff

generate:
	@go run ./internal/cmd/codegen

build:
	@go clean -cache
	@mkdir -p dist
	@go build -ldflags "-s -w" -o ./dist/ ./cmd/...

clean:
	@go clean -cache
	@rm -rf dist

tidy:
	@go mod tidy

update:
	@go get -u all

clean-sum:
	@rm go.sum

clean-cache:
	@go clean -modcache

sync:
	@go work sync

check: check-generated lint test
	@go build ./...
	@(cd benchmarks && go test ./...)

check-generated:
	@go run ./internal/cmd/codegen -check

test:
	@go test -race -timeout=20m $(test-options) ./...
	@(cd benchmarks && go test -race $(test-options) ./...)

# Runs the windows/amd64 tests from another OS, through Wine in Docker. Wine
# uses the Linux kernel, so a real Windows run still decides kernel behavior.
# The code generator's tests run the go command, which the image lacks.
test-windows:
	@docker build -q -t minivm-wine tools/wine > /dev/null
	@GOOS=windows GOARCH=amd64 go test -exec "$(CURDIR)/tools/wine/exec.sh" $(test-options) $$(go list ./... | grep -v /codegen)

# Coverage runs without the race detector, which `test` has: together they take
# many times as long as one after the other.
coverage:
	@go test -count=1 --coverprofile=coverage.out --covermode=atomic -coverpkg=./... $(test-options) ./...

# The baseline counts hand-written code only: generated files are left out of
# the total, which their size would otherwise decide.
coverage-check: coverage
	@module="$$(go list -m)"; \
	grep -rlE --include='*.go' '^// Code generated .* DO NOT EDIT\.$$' . | sed "s|^\.|$$module|; s|$$|:|" > coverage.generated; \
	grep -v -F -f coverage.generated coverage.out > coverage.source.out; \
	coverage="$$(go tool cover -func=coverage.source.out | awk '/^total:/ {gsub("%", "", $$3); print $$3}')"; \
	awk -v coverage="$$coverage" -v minimum="$(coverage-min)" 'BEGIN { \
		if (coverage + 0 < minimum + 0) { \
			printf "coverage %.1f%% is below baseline %.1f%%\\n", coverage, minimum; \
			exit 1; \
		} \
		printf "coverage %.1f%% meets baseline %.1f%%\\n", coverage, minimum; \
	}'

benchmark:
	@tmp="$$(mktemp)"; \
	trap 'rm -f "$$tmp"' EXIT; \
	(cd benchmarks && go test -run='^$$' -bench='^BenchmarkKernels$$' -benchmem -benchtime=$(benchmark-time) $(test-options) ./... > "$$tmp"); \
	status=$$?; \
	cat "$$tmp"; \
	test $$status -eq 0; \
	(cd benchmarks && go run ./cmd/benchreport -input "$$tmp" -output ../docs/benchmarks.md)

# benchmark-diff compares minivm's own tiers against base in alternating rounds,
# so drift on a shared machine lands on both sides.
benchmark-diff:
	@test -n "$(base)" || { echo "usage: make benchmark-diff base=<ref>"; exit 1; }
	@tmp="$$(mktemp -d)"; \
	trap 'git worktree remove --force "$$tmp/tree"; rm -rf "$$tmp"' EXIT; \
	git worktree add -q --detach "$$tmp/tree" "$(base)"; \
	(cd "$$tmp/tree/benchmarks" && go test -c -o "$$tmp/base.test" .); \
	(cd benchmarks && go test -c -o "$$tmp/head.test" .); \
	for round in $$(seq $(benchmark-rounds)); do \
		(cd "$$tmp/tree/benchmarks" && "$$tmp/base.test" -test.run='^$$' -test.bench='^BenchmarkKernels$$/./^(register|optimized|jit)$$' -test.benchtime=$(benchmark-time) >> "$$tmp/base.txt"); \
		(cd benchmarks && "$$tmp/head.test" -test.run='^$$' -test.bench='^BenchmarkKernels$$/./^(register|optimized|jit)$$' -test.benchtime=$(benchmark-time) >> "$$tmp/head.txt"); \
	done; \
	(cd "$$tmp" && go run $(benchstat) base.txt head.txt)

# A bump of .lighthouse-version reaches every checkout through its next check.
lighthouse:
	@test "$$(lighthouse --version 2>/dev/null)" = "lighthouse $(LIGHTHOUSE_VERSION)" || $(MAKE) install-lighthouse
	@lighthouse check

lint: vet lighthouse

fmt:
	@command -v $(GOIMPORTS) >/dev/null
	@$(GOIMPORTS) -w .

vet:
	@go vet ./...
	@(cd benchmarks && go vet ./...)

doc: init
	@godoc -http=:6060

fuzz:
	@go test -run='^$$' -fuzz='^FuzzInstructionRoundTrip$$' -fuzztime=10s -parallel=$(fuzz-parallel) $(test-options) ./instr
	@go test -run='^$$' -fuzz='^FuzzParse$$' -fuzztime=10s -parallel=$(fuzz-parallel) $(test-options) ./instr
