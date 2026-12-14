# syntax=docker/dockerfile:1.29.0@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# croc-quic relay image: one UDP port, nothing else. Clients run the croc
# binary itself (see README.md).
#
# Pinned for a reproducible build (spec N-2): the Go toolchain and the base
# image by tag and digest below, as is the Dockerfile frontend in the syntax
# line (digests read with `docker image inspect` on
# 14/12/2026; go1.27.5 is the toolchain of the benchmarked binaries), every
# Go module by go.sum (go mod verify). The lab target's apk packages are not
# pinned.
ARG GO_IMAGE=golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1
ARG RUNTIME_IMAGE=alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
RUN if [ -n "$TARGETVARIANT" ]; then export GOARM="${TARGETVARIANT#v}"; fi \
    && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
       go build -buildvcs=false -trimpath -tags netgo,osusergo \
       -ldflags="-s -w -buildid=" -o /out/croc .

# Image for docker-compose.yml (target "lab"): the same binary plus iproute2
# (tc netem, to shape a leg inside a container) and openssl (the lab CA,
# benchmark/harness/devca.sh). Not the default target.
FROM ${RUNTIME_IMAGE} AS lab
RUN apk add --no-cache iproute2 openssl
COPY --from=builder /out/croc /croc
COPY --chmod=0755 croc-entrypoint.sh /croc-entrypoint.sh
USER nobody
ENTRYPOINT ["/croc-entrypoint.sh"]
CMD ["relay"]

# Default target: the relay image.
FROM ${RUNTIME_IMAGE} AS relay
COPY --from=builder /out/croc /croc
COPY --chmod=0755 croc-entrypoint.sh /croc-entrypoint.sh
# The relay reads its settings from the environment: CROC_PORT, CROC_PASS
# (a value or a file such as a Docker secret), CROC_TLS_CERT and
# CROC_TLS_KEY (PEM files; without them a self-signed certificate is made
# at start and its SHA-256 printed for clients' --relay-cert-sha256),
# CROC_RETRY and the CROC_MAX_* / *_LIMIT admission limits.
ENV CROC_PORT=9009
EXPOSE 9009/udp
USER nobody
# UDP has no connect to probe: check that the relay's socket is bound.
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD netstat -uln | grep -q ":${CROC_PORT:-9009} " || exit 1
ENTRYPOINT ["/croc-entrypoint.sh"]
CMD ["relay"]
