# Results, 2026-12-30

Intel i5-9400 (6 cores), Linux 7.3.9, Go 1.25.6, grpc v1.80.0, drpc v1.1.1,
protobuf v1.36.12. Client and server share the machine and one process, over
loopback TCP. Medians of 10 runs with `GOGC=400` (see Reliability).

ogdlrf has been changed six times since the first measurement. "After change 4"
compares the original, the code of v2.4.0 and pbtcp; the sections after it give
the effect of each change. The tables from "Round trip, one connection" on describe the
original.

## After change 4 (v2.4.0)

Runs alternated, medians of 8, `GOGC=400`:

| Round trip | original | v2.4.0 | | pbtcp | v2.4.0 / pbtcp |
|---|---|---|---|---|---|
| small | 15.8 µs | 15.3 µs | within the noise | 12.7 µs | 1.2 |
| typical | 23.2 µs | 19.6 µs | -16% | 13.7 µs | 1.4 |
| list | 225 µs | 147 µs | -35% | 43 µs | 3.4 |
| blob | 829 µs | 179 µs | -78% | 107 µs | about 1.7 |

Allocations per call went from 48 to 24, 147 to 95, 4957 to 3352 and 87 to 27.

## Change 1: decoding from the buffer

Old and new builds run alternately, medians of 6, `GOGC=400`:

| | old | new | |
|---|---|---|---|
| small round trip | 16.5 µs | 15.6 µs | within the noise |
| typical round trip | 23.1 µs | 21.9 µs | -5% |
| list round trip | 225 µs | 195 µs | -13% |
| blob round trip | 902 µs | 236 µs | -74% |
| decode typical response | 3.15 µs | 1.87 µs | -41% |
| decode list response | 142 µs | 103 µs | -28% |
| decode blob response | 336 µs | 8.6 µs | -97% |

A blob call now allocates 561 KiB instead of 1118 KiB.

## Change 2: nodes in blocks

Measured the same way against change 1, medians of 8:

| | time | allocations | octets allocated |
|---|---|---|---|
| small round trip | within the noise | 46 to 42 | +3% |
| typical round trip | within the noise | 145 to 127 | +11% |
| list round trip | 196 to 169 µs (-14%) | 4955 to 4070 | -2% |
| blob round trip | within the noise | 47 to 43 | same |
| decode list response | 102 to 84 µs (-17%) | 3411 to 2528 | -5% |

Short messages allocate more octets because part of the last block is unused.

## Change 3: Out slices in blocks

Against change 2, medians of 8. `Out` slices now also have their exact size:

| | time | allocations | octets allocated |
|---|---|---|---|
| small round trip | within the noise | 42 to 36 | -9% |
| typical round trip | within the noise | 127 to 112 | -3% |
| list round trip | within the noise | 4070 to 3376 | -1% |
| blob round trip | within the noise | 43 to 37 | same |
| decode list response | 83 to 70 µs (-16%) | 2528 to 1837 | -3% |

What is left of decoding a list is two allocations for each of its 900 nodes:
the string, and the interface value that holds it.

## Change 4: encoding after the length

`conn.write` encodes behind the space for the length, into a buffer that the
connection keeps (up to 64 KiB). Against change 3, medians of 8:

| | time | allocations | octets allocated |
|---|---|---|---|
| small round trip | 15.2 to 14.3 µs (-6%) | 36 to 24 | -21% |
| typical round trip | 20.6 to 19.5 µs (-5%) | 112 to 95 | -25% |
| list round trip | 160 to 148 µs (-8%, p=0.05) | 3376 to 3352 | -25% |
| blob round trip | 258 to 184 µs (-29%) | 37 to 27 | -26% |

The gain on small is of the size of the drift between runs: "After change
4" does not confirm it.

## Change 5: looking for 0x00 with IndexByte

The encoder must check that a text holds no 0x00. It now uses
`strings.IndexByte` instead of a loop over the octets.

| | before | after | |
|---|---|---|---|
| encode blob response, 8 runs | 30.1 µs | 10.4 µs | -65% |
| blob round trip, 30 runs | 222 µs | 177 µs | -20% (p=0.004) |

pbtcp took 98 µs for the blob round trip in the same session. The other calls
did not change measurably.

## Change 6: size first, and a reused read buffer

The encoder computes the size of the stream and allocates once. ogdlrf keeps
the read buffer of a connection, up to 64 KiB. Medians of 10 against change 5:

| Encoding alone | time | allocations | octets allocated |
|---|---|---|---|
| typical request | 254 to 157 ns (-38%) | 5 to 1 | -61% |
| typical response | 500 to 380 ns (-24%) | 6 to 1 | -68% |
| list response | 18.4 to 17.0 µs (-7%) | 15 to 1 | -76% |
| blob response | within the noise | 3 to 1 | same |

No round trip changed measurably. They allocate 6 to 8% less, except blob,
whose messages are just over the 64 KiB that a connection keeps.

## Round trip, one connection (µs)

| Call | rawtcp | pbtcp | ogdlrf | drpc | grpc | ogdlrf / pbtcp |
|---|---|---|---|---|---|---|
| small | 11.8 | 12.5 | 15.7 | 50.0 | 95.0 | 1.3 |
| typical | 12.0 | 13.7 | 22.4 | 51.5 | 90.8 | 1.6 |
| list | 13.7 | 41 | 229 | 85 | 182 | about 5.5 |
| blob | 40.4 | 123 | 1379 | 273 | 410 | about 11 |

- For short messages ogdlrf is slower than bare protobuf but 2 to 6 times
  faster than the two complete RPC frameworks, which do more per call
  (streams, metadata, cancellation).
- For large messages the encoding dominates and ogdlrf is the slowest.

## Allocation per call, client and server together

| Call | pbtcp | ogdlrf | drpc | grpc |
|---|---|---|---|---|
| small | 224 B, 5 | 1128 B, 48 | 1.7 kB, 10 | 8.7 kB, 151 |
| typical | 696 B, 15 | 5184 B, 147 | 2.4 kB, 20 | 9.7 kB, 161 |
| list | 30 kB, 613 | 179 kB, 4957 | 37 kB, 618 | 39 kB, 756 |
| blob | 132 kB, 5 | 1145 kB, 87 | 209 kB, 10 | 151 kB, 174 |

## Throughput (thousand calls/s)

| Call, clients | rawtcp | pbtcp | ogdlrf | drpc | grpc |
|---|---|---|---|---|---|
| small, 1 | 83 | 80 | 63 | 19 | 11 |
| small, 6 | 298 | 276 | 236 | 111 | 71 |
| small, 24 | 389 | 368 | 310 | 123 | 87 |
| typical, 1 | 84 | 72 | 43 | 19 | 11 |
| typical, 6 | 295 | 248 | 175 | 102 | 69 |
| typical, 24 | 382 | 340 | 225 | 119 | 84 |
| list, 1 | 73 | 23 | 4.1 | 7.1 | 4.3 |
| list, 6 | 260 | 87 | 17 | 57 | 39 |
| list, 24 | 333 | 105 | 19 | 62 | 47 |

## Latency of the typical call (µs, 6 runs)

| | rawtcp | pbtcp | ogdlrf | drpc | grpc |
|---|---|---|---|---|---|
| p50 | 11.8 | 13.3 | 21.0 | 48.0 | 86.2 |
| p99 | 15.6 | 20.8 | 34.6 | 109 | 164 |

## Encoding alone

| Message | size, OGDL / pb (octets) | encode, OGDL / pb | decode, OGDL / pb |
|---|---|---|---|
| typical request | 85 / 72 | 245 / 74 ns | 1145 / 165 ns |
| typical response | 240 / 179 | 513 / 116 ns | 3129 / 261 ns |
| list response | 8004 / 5200 | 19.9 / 5.2 µs | 137 / 16 µs |
| blob response | 65548 / 65540 | 47 / 13 µs | 347 / 10 µs |

OGDL carries the field names and protobuf only field numbers, so part of the
difference is what a self-describing format costs.

## Where ogdlrf spends its time

From CPU profiles taken before these changes, with the default GC setting:

- typical: about half of the CPU time is system calls, which every system
  pays. `ParseBinary` is 22%, the largest part that belongs to OGDL.
- blob: `BinaryReader.record` is 61%. It reads one octet at a time through an
  interface, and grows the string by `append`, which is also why 64 KiB each
  way allocates over 1 MB.

## Reliability

- small and typical round trips repeat within 3%, except grpc small (8%).
  list and blob are much noisier: up to 23% and 58% depending on the system.
  Read those ratios as rough; the order of ogdlrf and pbtcp is not in doubt.
- The Encode, protobuf Decode and p99 figures also vary, by up to 46%, 29% and
  67%. Sizes and allocation counts are stable.
- Go's default GC setting collects continuously here, because the benchmark
  has almost no live data. That made the runs unstable and is unlike a real
  server with a larger heap. `GOGC=400` applies to all systems, but it favours
  those that allocate much, ogdlrf above all. With the default, ogdlrf against
  pbtcp was: small 15.5 / 12.5, typical 25.5 / 13.7, list 673 / 99 and blob
  2828 / 189 µs.
- The machine was a desktop in use, with CPU frequency scaling on.
- Over a real network, its delay would hide most of the difference for short
  messages.
