.PHONY: all build examples test test-unit test-race test-fuzz test-native test-integration \
	fmt fmt-check vet lint bench clean freebsd-check remote help

# Works with both FreeBSD make and GNU make: no GNU-only functions.

GOCMD=go
GOTEST=$(GOCMD) test
TEST_FLAGS=
FUZZTIME=30s
CC?=cc

# Remote FreeBSD test host used by `make remote T=<target>`.
TEST_HOST?=192.168.88.50
REMOTE_DIR?=go-freebsd-relay
T?=test-unit

EXAMPLES=examples/summary examples/hosts examples/tables examples/sessions

NATIVE_DIR=internal/native
NATIVE_CFLAGS=-std=c17 -Wall -Werror -g -fno-omit-frame-pointer \
	-Ithird_party/relayd/include -Ithird_party/relayd/stubs

all: fmt-check vet build

##@ Build

build: ## Build all packages and examples
	$(GOCMD) build ./...
	@for d in $(EXAMPLES); do \
		if [ -d $$d ]; then $(GOCMD) build -o $$d/main ./$$d || exit 1; fi; \
	done

##@ Testing

test: test-unit ## Alias for test-unit

test-unit: ## Unit tests (no root, no daemon; native tests run on FreeBSD only)
	$(GOTEST) $(TEST_FLAGS) -tags relaytesthelpers ./...

# On FreeBSD the race detector refuses to run with ASLR enabled: the cgo
# test binary exits before running any test while go test still reports
# ok. Rather than disable ASLR, refuse there; the race-relevant code is
# pure Go and is tested with -race on Linux/macOS.
test-race: ## Unit tests with the race detector (Linux/macOS)
	@if [ "$$(uname -s)" = FreeBSD ]; then \
		echo "test-race: the Go race detector needs ASLR disabled on FreeBSD; run it on Linux or macOS"; \
		exit 1; \
	fi
	$(GOTEST) $(TEST_FLAGS) -race -tags relaytesthelpers ./...

test-fuzz: ## Run every fuzz target for FUZZTIME each
	$(GOTEST) -run '^$$' -fuzz=FuzzReader -fuzztime=$(FUZZTIME) ./internal/imsg
	@if [ "$$(uname -s)" = "FreeBSD" ]; then \
		$(GOTEST) -tags relaytesthelpers -run '^$$' -fuzz=FuzzDecodeHost -fuzztime=$(FUZZTIME) ./internal/native; \
	fi

test-native: freebsd-check ## C shim tests with AddressSanitizer + UBSan (FreeBSD)
	$(CC) $(NATIVE_CFLAGS) -fsanitize=address,undefined \
		-o $(NATIVE_DIR)/shim_test $(NATIVE_DIR)/shim.c $(NATIVE_DIR)/shim_testhelpers.c $(NATIVE_DIR)/shim_test.c
	./$(NATIVE_DIR)/shim_test
	@rm -f $(NATIVE_DIR)/shim_test

test-integration: freebsd-check ## Integration tests against a real relayd (root)
	@if [ "$$(id -u)" -ne 0 ]; then \
		echo "Error: integration tests require root. Run: doas make test-integration"; \
		exit 1; \
	fi
	cd tests/integration && { trap 'sh ./cleanup.sh; exit 130' INT TERM; $(GOTEST) -tags integration -count=1 -p 1 -timeout 15m -v ./...; rc=$$?; sh ./cleanup.sh; exit $$rc; }

bench: ## Run benchmarks
	$(GOTEST) -run '^$$' -bench=. -benchmem ./...

##@ Code quality

fmt: ## Format Go sources
	gofmt -w .

fmt-check: ## Fail if any file is not gofmt-formatted
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "Not gofmt-formatted:"; echo "$$out"; exit 1; fi

vet: ## go vet (unit and integration build tags)
	$(GOCMD) vet ./...
	@if [ "$$(uname -s)" = "FreeBSD" ]; then cd tests/integration && $(GOCMD) vet -tags integration ./...; fi

lint: fmt-check vet ## fmt-check + vet (+ staticcheck when installed)
	@if command -v staticcheck >/dev/null 2>&1; then staticcheck ./...; fi

##@ Remote FreeBSD host

remote: ## Copy the tree to TEST_HOST and run `make T` there (T=test-integration runs under doas)
	git ls-files -z -co --exclude-standard | COPYFILE_DISABLE=1 tar --null -T - -cf - | \
		ssh $(TEST_HOST) sh -c "'rm -rf $(REMOTE_DIR) && mkdir -p $(REMOTE_DIR) && tar -xf - -C $(REMOTE_DIR) 2>/dev/null'"
	@if [ "$(T)" = "test-integration" ]; then \
		ssh $(TEST_HOST) sh -c "'cd $(REMOTE_DIR) && doas env PATH=\$$PATH:/usr/local/bin HOME=\$$HOME RELAY_TEST_ENABLE_PF=$(RELAY_TEST_ENABLE_PF) make $(T)'"; \
	else \
		ssh $(TEST_HOST) sh -c "'cd $(REMOTE_DIR) && make $(T)'"; \
	fi

##@ Maintenance

clean: ## Remove build artifacts
	$(GOCMD) clean
	rm -f coverage.out coverage.html $(NATIVE_DIR)/shim_test
	@for d in $(EXAMPLES); do rm -f $$d/main; done

freebsd-check:
	@test "$$(uname -s)" = "FreeBSD" || { echo "Error: requires FreeBSD"; exit 1; }

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} \
		/^##@/ { printf "\n%s\n", substr($$0, 5) } \
		/^[a-zA-Z0-9_-]+:.*## / { printf "  %-18s %s\n", $$1, $$2 }' Makefile
