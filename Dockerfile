# syntax=docker/dockerfile:1
# croc-quic relay image: one UDP port, nothing else. Clients run the croc
# binary itself (see README.md).
#
# Pinned for a reproducible build (spec N-2): the Go toolchain and the base
# image by tag and digest below, every Go module by go.sum (go mod verify).
ARG GO_IMAGE=golang:1.27.4-alpine
ARG RUNTIME_IMAGE=alpine:3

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
