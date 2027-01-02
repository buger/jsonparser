SOURCE = parser.go
CONTAINER = jsonparser
SOURCE_PATH = /go/src/github.com/buger/jsonparser
BENCHMARK = JsonParser
BENCHTIME = 5s
FUZZTIME ?= 20s
TEST = .
DRUN = docker run -v `pwd`:$(SOURCE_PATH) -i -t $(CONTAINER)

build:
	docker build -t $(CONTAINER) .

race:
	$(DRUN) env GORACE="halt_on_error=1" go test ./... $(ARGS) -v -race -timeout 5m

bench:
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -benchtime $(BENCHTIME) -v

bench_local:
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench . $(ARGS) -benchtime $(BENCHTIME) -v

profile:
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -memprofile mem.mprof -v
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -cpuprofile cpu.out -v
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -c

test: check-generated
	$(DRUN) go test $(LDFLAGS) ./... -run $(TEST) -timeout 10s $(ARGS) -v

.PHONY: test-c
test-c:
	@set -eu; work=$$(mktemp -d); trap 'rm -r "$$work"' EXIT; \
	for flags in "" "-DJP_PORTABLE"; do \
		$(CC) -std=c11 -O2 -Wall -Wextra -Wpedantic -Werror $$flags c/jsonparser.c c/test.c -o "$$work/test"; \
		"$$work/test"; \
	done
	CC="$(CC)" python3 -B c/differential.py

# Compare against pristine Go source before any instrumentation.
.PHONY: check-generated check-coverage test-full
check-generated:
	@set -eu; work=$$(mktemp -d); trap 'rm -r "$$work"' EXIT; \
	mkdir -p "$$work/internal/eachkey"; \
	cp internal/eachkey/eachkey.go.tmpl "$$work/internal/eachkey/"; \
	go build -o "$$work/generate" ./internal/eachkey; \
	mkdir "$$work/missing"; \
	status=0; (cd "$$work/missing" && ../generate) 2>"$$work/diagnostic" || status=$$?; \
	test "$$status" = 1 && test -s "$$work/diagnostic" && test ! -e "$$work/missing/eachkey.go" || { echo "unexpected generator failure behavior"; exit 1; }; \
	(cd "$$work" && ./generate); \
	diff -u eachkey.go "$$work/eachkey.go"

# Check each build independently so a hit in one cannot mask a miss in another.
check-coverage:
	@set -eu; work=$$(mktemp -d); trap 'rm -r "$$work"' EXIT; \
	for tag in "" appengine appenginevm tinygo; do \
		echo "Go statement coverage ($${tag:-default})"; \
		go test -count=1 -tags="$$tag" -coverpkg=./... -coverprofile="$$work/unit.cover" ./...; \
		awk -f proof/check-coverage.awk "$$work/unit.cover"; \
	done

# Run the full suite under the race detector separately from Proof instrumentation.
test-full: check-generated check-coverage
	go test ./... -count=1 -race -timeout 5m

# Exercise the portable scanner locally, then compile the library for
# representative targets supported by the installed Go toolchain.
.PHONY: check-portability
check-portability:
	go test -tags purego ./...
	@set -eu; targets=$$(go tool dist list); \
	for pair in linux/386 linux/arm linux/arm64 linux/amd64 linux/ppc64le \
	            linux/riscv64 linux/s390x windows/amd64 windows/arm64 freebsd/amd64 js/wasm; do \
		if ! echo "$$targets" | grep -qx "$$pair"; then echo "Unsupported by toolchain: $$pair"; continue; fi; \
		echo "Building $$pair"; \
		CGO_ENABLED=0 GOOS=$${pair%/*} GOARCH=$${pair#*/} go build .; \
	done

# Structure-aware JSON fuzzer (grammar-based, far faster than generic
# libFuzzer for finding parser-specific defects). See json_fuzz_test.go.
fuzz-json:
	go test -run='^$$' -fuzz=FuzzJSONStructureAware -fuzztime=$(FUZZTIME) .

fmt:
	$(DRUN) go fmt ./...

vet:
	$(DRUN) go vet ./...

bash:
	$(DRUN) /bin/bash
