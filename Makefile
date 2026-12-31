# Recipes need bash (for pipefail) and grep, diff, cp and mv. On Windows
# that is Git's bash, and Git's usr/bin goes on PATH because Git bash does
# not put its coreutils there when make starts it from PowerShell. Set
# GIT_BASH if Git is installed elsewhere. Every other host uses /bin/bash.
ifeq ($(OS),Windows_NT)
  GIT_BASH ?= C:/PROGRA~1/Git/usr/bin/bash.exe
  SHELL := $(GIT_BASH)
  export PATH := $(dir $(GIT_BASH)):$(PATH)
else
  SHELL := /bin/bash
endif
.SHELLFLAGS := -eu -o pipefail -c

# Each run uses the Go it finds, never one go.mod selects; scripts/check_module.py
# fails unless that Go is go1.27.5 (row S38 of the 0001 MADR, as amended).
export GOTOOLCHAIN := local

GO ?= go
# The Windows runner names Python `python`; CI passes PYTHON there.
PYTHON ?= python3
GOLANGCI_LINT ?= golangci-lint
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.9.0
# The phase whose plants `make plants` runs; empty runs every plant.
PHASE ?=

.PHONY: check-records markdownlint test race vet fmt-check tidy-check lint module-check vuln \
	test-scripts ci-steps-check plants plants-windows parity bench-gate ci-local pre-add-check cross-check

check-records:
	$(PYTHON) scripts/check_records.py --check-all

markdownlint:
	npx --yes markdownlint-cli2@0.23.2

# Each package's test binary may run this long, not go test's default 10m:
# internal/mutate runs go test itself, and its fixtures expected to finish give
# each of those commands 20m, with three such runs in series in one test
# (0003-PLAN-fast-mutation-runs.md, deviation of 2026-12-30).
TEST_TIMEOUT := 60m

test:
	$(GO) test -timeout $(TEST_TIMEOUT) -shuffle=on ./...

race:
	$(GO) test -race -timeout $(TEST_TIMEOUT) -shuffle=on ./...

vet:
	$(GO) vet ./...

fmt-check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt -l lists:"; gofmt -l .; exit 1; }

# The nested bench/ module (P5) has its own tidy gate.
tidy-check:
	$(GO) mod tidy -diff
	$(if $(wildcard bench/go.mod),$(GO) -C bench mod tidy -diff)

lint:
	$(GOLANGCI_LINT) run ./...

# internal/mutate has per-OS files (freespace_unix.go, freespace_windows.go)
# whose syscall types differ by architecture: vet them, tests included, for
# the 32-bit targets lint does not cover (0003-PLAN-fast-mutation-runs.md, FM1).
cross-check:
	CGO_ENABLED=0 GOOS=linux GOARCH=386 $(GO) vet ./internal/mutate
	CGO_ENABLED=0 GOOS=linux GOARCH=arm $(GO) vet ./internal/mutate
	CGO_ENABLED=0 GOOS=windows GOARCH=386 $(GO) vet ./internal/mutate

module-check:
	$(PYTHON) scripts/check_module.py

vuln:
	$(GO) run $(GOVULNCHECK) ./...

test-scripts:
	$(PYTHON) -m unittest discover -s scripts -p "test_*.py"

ci-steps-check:
	$(PYTHON) scripts/check_ci_steps.py

plants:
	$(PYTHON) scripts/plants.py $(if $(PHASE),--phase $(PHASE),--all)

# The plants caught only on Windows, where their tests run against real
# processes (they skip elsewhere). Run on a Windows host: make PYTHON=python
# plants-windows (0003-PLAN-fast-mutation-runs.md, pass 4 of the sweep).
plants-windows:
	$(PYTHON) scripts/plants.py --all --plants testdata/plants-windows.json

# G-parity: regenerate a scratch clone of acp-go-sdk2 at the commit
# testdata/sources.json records through the split engine, and require it
# unchanged (rows S22 and S38). ACP_CLONE names the clone; there is no default.
parity:
	@test -n "$(ACP_CLONE)" || { echo "parity: set ACP_CLONE to a scratch clone of acp-go-sdk2" >&2; exit 2; }
	$(PYTHON) scripts/parity.py acp --clone "$(ACP_CLONE)"

# scripts/bench_gate.py arrives in phase P7
# (docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md). Until then
# this target refuses rather than passes.

bench-gate:
	@echo "bench-gate: scripts/bench_gate.py is not built yet (0001-PLAN phase P7)" >&2; exit 2

# Every make target .github/workflows/ci.yml runs, in the order it runs them
# (scripts/check_ci_steps.py keeps the two lists equal).
ci-local: module-check test race vuln fmt-check vet tidy-check lint check-records markdownlint \
	ci-steps-check test-scripts

# The checks to run before staging: formatting, vet, lint, tidiness, the module
# gate, the scripts' tests and the record checks.
pre-add-check: fmt-check vet lint cross-check tidy-check module-check test-scripts ci-steps-check check-records markdownlint
