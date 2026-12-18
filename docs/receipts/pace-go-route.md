# Pace on the Go route: receipts

The Go route's record for std `pace`, moved from [docs/spec/stdlib.md](../spec/stdlib.md)
("Pacing" 7 and 8) when `cmd/ergo/dash_gui_test.go` and
`cmd/ergo/testdata/dash-gui/control` left the tree (PACE-NATIVE-DASH-GUI-GO-TEST-LEAVES).
On the native runtime the laws in `std/pace` and `examples/dash-gui/script` hold the
proof; these numbers are the floor the native receipt compares against.

## Reading the heap (Pacing 3)

Recorded in `e459f2dfed` ("feat(std): pace, the pacing contract: Pacing{Edge()} with
Default, Percent, AtEdges and Counting, laws and ledger rows (PACE1)", 2026-11-17):
Go's heap size costs a stop of the world to read (`runtime.ReadMemStats`, about 17,000
instructions at `GOMAXPROCS=4`, measured; `runtime/metrics.Read` fills a slice in place,
which the value rule for slices at the Go boundary does not allow).

## Receipt (Pacing 7)

PACE1, measured 2026-11-17 at load 56 to 87, user instructions per frame, the slope from
2,000 to 12,000 frames of `dash-gui play -seed 3`, `GOMAXPROCS=1`, median of 5, spread
under 1.3%, recorded in commit `117c74f3003f8a50cab945011bddf7efc5834e8b`: `-pace default`
134,844 (base 134,841); `-pace edges` 131,800; `-pace percent` (400, an arm removed with
`NewPercent`, 6) 139,095; `GOGC=off`, the collector floor, 124,541. So the collector costs
10,300 instructions per frame by default and 7,260 at edges (0.70), and `GOGC=400` costs
more than the runtime's own heap floor (1.42). The hand Go control
(`cmd/ergo/testdata/dash-gui/control`) is 43,874 with or without `GOGC=off`: it allocates
almost nothing per frame. dash-gui's frame is 3.0 times the control at edges; the gap is
the queues and the allocations, not the collector (a symbol profile at edges: `selectgo`,
locks and `closechan` lead; allocation 13%, marking 6%). Peak RSS: 59 MB default, 76 MB
edges, 81 MB percent; the control 3.7 MB. dash-gui keeps 16 MB live in its rings, so a
collection at an edge still marks them; the frame model of levers.md (8.4 MB of boxes per
frame, 1 MB live) is where the edge pays most (0.44).

## Receipt of holds (Pacing 8)

PACE2, measured 2026-11-17 at load 70 to 90, same counts and conditions, `dash-gui play
-seed 3`, recorded in commit `80ea96e657eac2b31a6ec3a980e3466fcc8e929d`. A script of
requests, 250 against 1,500 lines of `run 8`: `-pace default` 138,140; `-pace edges`
132,205; `-pace edges -hold 8` (each request held) 132,786; `GOGC=off` 125,557; the hand
Go control, the Go-runtime floor, 43,923. So a held request costs 581 instructions per
frame over plain edges (0.44%: a `Hold` and `Release` per 8 frames and the collection moved
to the request's end; 16 forced cycles against 17), and the collector part is 7,229 against
the default's 12,583 (0.57). One run held whole (`run 12000` against `run 2000`, `-hold
12000`): 135,502, between edges (131,814) and default (137,527), since inside a long hold
only Go's memory limit collects, inside units of work: a hold is for a request or a
gesture, not for playback. Edges with holds are 3.02 times the floor; the gap is PACE1's
(queues and allocation), not the collector.
