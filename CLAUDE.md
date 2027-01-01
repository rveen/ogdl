# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Run all tests
go test ./...

# Run tests with verbose output
go test -v ./...

# Run a single test
go test -run TestName .

# Build CLI tools
go build ./cmd/gpath
go build ./cmd/gtemplate
go build ./cmd/json2ogdl
go build ./cmd/xml2ogdl
```

## What This Library Does

OGDL (Ordered Graph Data Language) is a text format for trees/graphs where indentation defines structure — a compact alternative to XML/JSON. This Go library parses OGDL text into an in-memory tree and provides path-based access, template processing, and expression evaluation.

## Architecture

The central type is `Graph` (graph.go):
```go
type Graph struct {
    This interface{}  // Node value
    Out  []*Graph     // Child nodes
}
```

All nil-safety is handled inside Graph methods — callers can chain without nil checks.

**Layers from bottom to top:**

1. **Lexer** (`lexer.go`) — buffered Unicode reader, base for parser
2. **Parser** (`parser.go`, `block.go`, `event.go`) — parses OGDL text into events; `event.go` assembles events into a `Graph` tree. Entry points: `FromString`, `FromBytes`, `FromFile`, `FromReader`
3. **Type conversion** (`gettypes.go`) — 20+ methods to convert `interface{}` node values to Go types (`String`, `Int64`, `Float64`, `Bool`, etc.). Most accept a default value as an optional argument.
4. **Expression/path evaluation** (`eval.go`, `expression.go`) — `g.Eval(path)` walks a path expression against the graph; supports dot-notation, indices, function calls via reflection
5. **Template engine** (`template.go`, `flow.go`, `function.go`) — `$var`, `$(expr)`, `$if/$for/$end` directives; functions are called via Go reflection on objects embedded in the graph
6. **Encoding** (`encoding.go`, `binary.go`) — JSON↔OGDL conversion; compact binary format

**Sub-packages:**
- `io/gxml/` — XML → OGDL parsing
- `ogdlrf/` — Remote function calls (client/server)
- `cmd/` — CLI tools (gpath, gtemplate, json2ogdl, xml2ogdl)

## Key Conventions

- Type conversion methods follow two patterns: `g.Int64(default)` (returns default on nil/error) vs `g.GetInt64()` (returns `(int64, error)`)
- `g.Get("a.b.c")` navigates dot-separated paths; returns nil *Graph (not panic) on missing nodes
- `g.Node("name")` finds a direct child by name; `g.NodeOrNew("name")` creates it if absent
- The `Text()` method serializes back to OGDL text; `Show()` prints to stdout for debugging
