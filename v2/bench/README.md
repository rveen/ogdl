# Remote function benchmark

Compares `v2/ogdlrf` with RPC over protocol buffers, for calls whose arguments
and results are strings. Results: [RESULTS.md](RESULTS.md).

This is a separate Go module, so that `ogdl/v2` keeps no dependencies. Trees
are built node by node and travel as binary OGDL; no OGDL text is parsed.

| System | What it is |
|---|---|
| rawtcp | pre-encoded messages, never decoded: the floor |
| ogdlrf | `v2/ogdlrf`, protocol 2 |
| pbtcp | vtprotobuf messages in the framing of ogdlrf protocol 2 |
| drpc | storj.io/drpc with vtprotobuf messages |
| grpc | google.golang.org/grpc, standard codec |

| Call | Request | Response |
|---|---|---|
| small | 1 string of 16 octets | 1 string of 16 |
| typical | 4 strings of 16 | 8 named strings, about 20 each |
| list | 1 string of 16 | 100 records of 4 short named strings |
| blob | 1 string of 64 KiB | the same |

## Running

    go test .                      # all systems return the same strings
    GOGC=400 go test -run xxx -bench Call -benchtime 100ms -count 10 . | tee call.txt
    benchstat -col /sys call.txt

The other benchmarks are `Throughput`, `Latency` (p50, p99), and `Encode` and
`Decode` (no network; compare with `-col /enc`). Run them one at a time.
RESULTS.md explains `GOGC=400`.

## Regenerating pb/

Only needed after changing `pb/bench.proto`. With `buf`, `protoc-gen-go`
v1.36.12, `protoc-gen-go-grpc` v1.6.2, `protoc-gen-go-vtproto` v0.6.0 and
`protoc-gen-go-drpc` v1.1.1 in the path: `cd pb && buf generate`.
