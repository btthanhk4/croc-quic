BINARY := croc
BUILD_FLAGS := -buildvcs=false -trimpath -tags netgo,osusergo
LDFLAGS := -s -w -buildid=
LINUX_ARCH ?= amd64
# Experiments for `make campaign`, in the order the measured campaign ran.
EXPS ?= E2 E3 E5 E6 E7 E4 E8 E1
PYTHON ?= python3

.PHONY: build build-linux test race ci bench-binaries bench campaign analyze plots acceptance docker compose-demo clean

build:
	CGO_ENABLED=0 go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY) .

# Override LINUX_ARCH to build for another Linux architecture (e.g. arm64).
build-linux:
	GOOS=linux GOARCH=$(LINUX_ARCH) $(MAKE) build

test:
	go test -count=1 ./...

race:
	go test -race -count=1 ./...

# AC-1: gofmt, vet, staticcheck, build, test and race test, logs kept under
# benchmark/results/ci/<UTC timestamp>/.
ci:
	benchmark/ci/run-ci.sh

# The two binaries the benchmark harness runs (needs ../croc-v11.7.2 with
# benchmark/baseline-patch applied). Run as the normal user.
bench-binaries:
	benchmark/harness/build-binaries.sh

# One experiment: make bench EXP=E2 (as root: network namespaces, tc).
bench:
	@test -n "$(EXP)" || { echo "usage: make bench EXP=E2" >&2; exit 1; }
	$(PYTHON) benchmark/harness/bench.py --exp $(EXP) --resume

campaign:
	benchmark/harness/campaign.sh $(EXPS)

analyze:
	$(PYTHON) benchmark/analysis/analyze.py $(EXPS)

plots:
	$(PYTHON) benchmark/analysis/plots.py $(EXPS)

acceptance:
	$(PYTHON) benchmark/acceptance/acceptance.py

docker:
	docker build -t croc-quic .

# Relay, sender and receiver on two networks; one 20 MiB transfer.
compose-demo:
	docker compose up --build --abort-on-container-exit sender

clean:
	rm -f $(BINARY)
