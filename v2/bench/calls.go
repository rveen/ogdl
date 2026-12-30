// Package bench compares OGDL remote functions (v2/ogdlrf) with RPC systems
// based on protocol buffers. See README.md.
package bench

import (
	"net"
	"strings"
)

// Sink receives every string of a response, in a fixed order. The tests keep
// them, to compare the systems; the benchmarks only add up their lengths, so
// that reading a response costs the same everywhere.
type Sink struct {
	Keep bool
	Strs []string
	N    int
}

func (s *Sink) Add(v string) {
	s.N += len(v)
	if s.Keep {
		s.Strs = append(s.Strs, v)
	}
}

// Client is one connection to a server. It is used by one goroutine at a time.
type Client interface {
	Small(id string, s *Sink) error
	Typical(id, item, site, user string, s *Sink) error
	List(group string, s *Sink) error
	Blob(data string, s *Sink) error
	Close() error
}

// System is an RPC system under test. Serve serves ln in the background and
// returns a function that stops it.
type System struct {
	Name  string
	Serve func(ln net.Listener) (stop func())
	Dial  func(addr string) (Client, error)
}

// Systems are the systems compared.
var Systems = []System{
	{"rawtcp", serveRaw, dialRaw},
	{"ogdlrf", serveOGDL, dialOGDL},
	{"pbtcp", servePB, dialPB},
	{"drpc", serveDRPC, dialDRPC},
	{"grpc", serveGRPC, dialGRPC},
}

// Arguments of the calls: 16 octets each, except the blob.
const (
	argID   = "ID-0000000012345"
	argItem = "ITEM-00000098765"
	argSite = "SITE-MADRID-0001"
	argUser = "user.name.000042"
)

var argBlob = strings.Repeat("0123456789abcdef", 4096) // 64 KiB

// The parts of the responses that do not come from the arguments.
const (
	resName    = "Maria Garcia R.."
	resStatus  = "in transit, on schedule"
	resCreated = "2026-12-30T10:15:30.000Z"
	resCarrier = "Transportes del Norte SA"
	resAddress = "Calle Mayor 12, 28013 Madrid"

	listLen = 100
	recName = "Maria Garcia"
	recRole = "engineer"
	recCity = "Madrid"
)

// Calls are the workloads.
var Calls = []struct {
	Name string
	Do   func(Client, *Sink) error
}{
	{"small", func(c Client, s *Sink) error { return c.Small(argID, s) }},
	{"typical", func(c Client, s *Sink) error { return c.Typical(argID, argItem, argSite, argUser, s) }},
	{"list", func(c Client, s *Sink) error { return c.List(argID, s) }},
	{"blob", func(c Client, s *Sink) error { return c.Blob(argBlob, s) }},
}
