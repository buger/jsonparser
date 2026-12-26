SOURCE = parser.go
CONTAINER = jsonparser
SOURCE_PATH = /go/src/github.com/buger/jsonparser
BENCHMARK = JsonParser
BENCHTIME = 5s
TEST = .
DRUN = docker run -v `pwd`:$(SOURCE_PATH) -i -t $(CONTAINER)

build:
	docker build -t $(CONTAINER) .

race:
	$(DRUN) --env GORACE="halt_on_error=1" go test ./. $(ARGS) -v -race -timeout 15s

bench:
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -benchtime $(BENCHTIME) -v

bench_local:
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench . $(ARGS) -benchtime $(BENCHTIME) -v

profile:
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -memprofile mem.mprof -v
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -cpuprofile cpu.out -v
	$(DRUN) go test $(LDFLAGS) -test.benchmem -bench $(BENCHMARK) ./benchmark/ $(ARGS) -c

test: check-generated
	$(DRUN) go test $(LDFLAGS) ./ -run $(TEST) -timeout 10s $(ARGS) -v

# Compare against pristine Go source before any instrumentation.
.PHONY: check-generated test-full
check-generated:
	@set -eu; work=$$(mktemp -d); trap 'rm -r "$$work"' EXIT; \
	mkdir -p "$$work/internal/eachkey"; \
	cp internal/eachkey/eachkey.go.tmpl "$$work/internal/eachkey/"; \
	go build -o "$$work/generate" ./internal/eachkey; \
	(cd "$$work" && ./generate); \
	diff -u eachkey.go "$$work/eachkey.go"

# Run the full suite under the race detector separately from Proof instrumentation.
test-full: check-generated
	go test ./... -count=1 -race -timeout 5m

# Structure-aware JSON fuzzer (grammar-based, far faster than generic
# libFuzzer for finding parser-specific defects). See json_fuzz_test.go.
fuzz-json:
	go test -run='^$$' -fuzz=FuzzJSONStructureAware -fuzztime=$(FUZZTIME) ./...

fmt:
	$(DRUN) go fmt ./...

vet:
	$(DRUN) go vet ./.

bash:
	$(DRUN) /bin/bash