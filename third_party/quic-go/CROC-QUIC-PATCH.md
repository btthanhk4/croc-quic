# quic-go v0.66.0 with one croc-quic patch

This is quic-go v0.66.0 (MIT, see LICENSE), copied from the module cache
without its tests, examples and the http3, interop and integration-test
packages, which croc-quic does not use. `go.mod` of croc-quic points to it with
a `replace` directive.

The only change is `Config.CongestionFlows`, with `Conn.SetCongestionFlows` to
change it on a running connection: the Reno sender can emulate an
ensemble of n Reno flows sharing the path, as Chromium's QUIC did with
`num_connections`:

- a congestion event multiplies the window by (n-1+0.7)/n instead of 0.7;
- congestion avoidance grows the window by n packets per round trip.

Files changed: `interface.go`, `config.go`, `connection.go`,
`internal/ackhandler/sent_packet_handler.go`,
`internal/congestion/reno_sender.go`. Search for "croc-quic patch".

Why: croc over TCP sends data on 4 TCP connections, each with its own window,
so a loss halves one of them. croc-quic carries the same 4 streams on one QUIC
connection, so every loss cut the whole window, and transfers with 1 % loss or
more were 29-105 % slower (experiments E3 and E5). Measurements of the patch:
experiment OPT1 (`benchmark/configs/OPT1.json`, `benchmark/results/processed/OPT1/`),
summarised in `docs/speed-1712.md`. The price is a larger share of a shared
bottleneck: against 4 TCP flows croc-quic gets 43-61 %, croc v11 24-35 %
(experiment OPT3).

`src/quictransport/params.go` sets `CongestionFlows` to 4 for file transfers
and the relay, and to 1 for live clients. The relay switches a connection to 1
when it turns out to belong to a live room (`src/livestream/hub.go`): with 4, a
viewer behind a 200 kbit/s link got 1 frame per second instead of 4-5 and twice
the delay. `CROC_CONGESTION_FLOWS=1` brings
back plain Reno (experiments only).
