# quic-go v0.66.0 with croc-quic's patches

This is quic-go v0.66.0 (MIT, see LICENSE), copied from the module cache
without its tests, examples and the http3, interop and integration-test
packages, which croc-quic does not use. `go.mod` of croc-quic points to it with
a `replace` directive. Every change carries the words "croc-quic patch". The
test files here (`*_croc_test.go`, `loss_gate_test.go`) are croc-quic's own; run
them from this directory with `go test ./internal/...`.

## Congestion control

1. **Several flows in one connection**: `Config.CongestionFlows`, and
   `Conn.SetCongestionFlows` for a running connection. The Reno sender emulates
   n Reno flows, as Chromium's QUIC did with `num_connections`: a congestion
   event multiplies the window by (n-1+0.7)/n instead of 0.7, and congestion
   avoidance adds n packets per round trip. croc over TCP has 4 connections,
   each with its own window; croc-quic carries their 4 streams in one.
   File transfers and the relay use 4, live clients 1. The relay switches a
   connection to 1 when it turns out to belong to a live room
   (`src/livestream/hub.go`): with 4, a viewer behind a 200 kbit/s link got 1
   frame per second instead of 4-5 and twice the delay.
2. **Random loss**: `Config.TolerateRandomLoss`, `internal/congestion/loss_gate.go`.
   A packet lost while the RTT shows no queue at the bottleneck does not shrink
   the window, as long as at most 10 % of the packets are lost.
3. **First window**: `internal/congestion/initial_window.go`. The first RTT
   sample of a file transfer sets the initial window to 10 Mbit/s times the
   RTT, between 32 and 256 packets. RFC 9002 section 7.2 recommends 10 packets;
   quic-go starts with 32.

`src/quictransport/params.go` selects them. For experiments,
`CROC_CONGESTION_FLOWS=1` goes back to one flow and `CROC_LOSS_GATE=0` to a
smaller window after every loss.

## Packet I/O

4. **Receive queue**: a connection keeps up to 2048 received packets instead of
   256 (`internal/protocol/params.go`). At 1 Gbit/s 256 packets come in during
   3 ms; what did not fit was dropped and sent again.
5. **UDP_GRO** on Linux 5.0 and later (`internal/udp/conn_linux.go`,
   `conn_oob.go`): the kernel hands over consecutive datagrams of a flow as one
   message, which is split again here. `QUIC_GO_DISABLE_GRO=true` turns it off.
6. **Batches**: a GSO message holds 45 packets instead of 14
   (`internal/protocol/protocol.go`), and the run loop takes up to 128 waiting
   packets per round instead of 32 (`connection.go`).

## Measurements

`docs/speed-1712.md`: experiments OPT1 to OPT3 for the first change, OPT3 to
OPT8 for the others. The price of 4 flows is a larger share of a bottleneck
that is shared with other traffic, about half against 4 TCP flows.
