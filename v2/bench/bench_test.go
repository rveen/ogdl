package bench

import (
	"net"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/rveen/ogdl/v2"
	"github.com/rveen/ogdl/v2/bench/pb"
)

// start serves sys on a loopback port and opens n clients, each with its own
// connection, already used once.
func start(tb testing.TB, sys System, n int) []Client {
	tb.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	stop := sys.Serve(ln)
	cs := make([]Client, n)
	for i := range cs {
		if cs[i], err = sys.Dial(ln.Addr().String()); err != nil {
			tb.Fatal(err)
		}
		if err = cs[i].Small(argID, &Sink{}); err != nil {
			tb.Fatal(err)
		}
	}
	tb.Cleanup(func() {
		for _, c := range cs {
			c.Close()
		}
		stop()
	})
	return cs
}

// expected is what every call must return, written out independently of the
// handlers.
func expected(call string) []string {
	switch call {
	case "small":
		return []string{resName}
	case "typical":
		return []string{argID, argItem, argSite, argUser, resStatus, resCreated, resCarrier, resAddress}
	case "list":
		var l []string
		for i := 0; i < listLen; i++ {
			l = append(l, argID, recName, recRole, recCity)
		}
		return l
	case "blob":
		return []string{argBlob}
	}
	return nil
}

func TestSameStrings(t *testing.T) {
	for _, sys := range Systems {
		t.Run(sys.Name, func(t *testing.T) {
			c := start(t, sys, 1)[0]
			for _, call := range Calls {
				// Twice, so that a reused buffer would show.
				for i := 0; i < 2; i++ {
					s := &Sink{Keep: true}
					if err := call.Do(c, s); err != nil {
						t.Fatalf("%s: %v", call.Name, err)
					}
					if sys.Name == "rawtcp" {
						// Not decoded: only the size can be checked.
						if want := len(rawResponses[call.Name]) - 4; s.N != want {
							t.Errorf("%s: %d octets, want %d", call.Name, s.N, want)
						}
						continue
					}
					if !reflect.DeepEqual(s.Strs, expected(call.Name)) {
						t.Errorf("%s: wrong strings", call.Name)
					}
				}
			}
		})
	}
}

// BenchmarkCall is one round trip after another on one connection.
func BenchmarkCall(b *testing.B) {
	for _, call := range Calls {
		for _, sys := range Systems {
			b.Run("call="+call.Name+"/sys="+sys.Name, func(b *testing.B) {
				c := start(b, sys, 1)[0]
				s := &Sink{}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if err := call.Do(c, s); err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
			})
		}
	}
}

// BenchmarkLatency times each round trip and reports percentiles.
func BenchmarkLatency(b *testing.B) {
	for _, call := range Calls {
		for _, sys := range Systems {
			b.Run("call="+call.Name+"/sys="+sys.Name, func(b *testing.B) {
				c := start(b, sys, 1)[0]
				s := &Sink{}
				d := make([]time.Duration, b.N)
				b.ResetTimer()
				for i := range d {
					t := time.Now()
					if err := call.Do(c, s); err != nil {
						b.Fatal(err)
					}
					d[i] = time.Since(t)
				}
				b.StopTimer()
				sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
				b.ReportMetric(float64(d[len(d)/2]), "p50-ns")
				b.ReportMetric(float64(d[len(d)*99/100]), "p99-ns")
			})
		}
	}
}

// BenchmarkThroughput shares the calls among clients that run at once, each
// on its own connection.
func BenchmarkThroughput(b *testing.B) {
	for _, call := range Calls[:3] {
		for _, n := range []struct {
			name string
			n    int
		}{{"1", 1}, {"6", 6}, {"24", 24}} {
			for _, sys := range Systems {
				b.Run("call="+call.Name+"/clients="+n.name+"/sys="+sys.Name, func(b *testing.B) {
					cs := start(b, sys, n.n)
					var wg sync.WaitGroup
					b.ResetTimer()
					for i, c := range cs {
						calls := b.N / n.n
						if i < b.N%n.n {
							calls++
						}
						wg.Add(1)
						go func() {
							defer wg.Done()
							s := &Sink{}
							for ; calls > 0; calls-- {
								if err := call.Do(c, s); err != nil {
									b.Error(err)
									return
								}
							}
						}()
					}
					wg.Wait()
					b.StopTimer()
					b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "calls/s")
				})
			}
		}
	}
}

// codec is one message in one encoding.
type codec struct {
	name   string
	encode func() ([]byte, error)
	decode func([]byte) error
}

func ogdlCodec(name string, n *ogdl.Node) codec {
	return codec{name + "/enc=ogdl", n.MarshalBinary, func(b []byte) error {
		_, err := ogdl.ParseBinary(b)
		return err
	}}
}

type vtMessage interface {
	message
	MarshalVT() ([]byte, error)
}

func pbCodec(name string, m vtMessage, empty func() vtMessage) codec {
	return codec{name + "/enc=pb", m.MarshalVT, func(b []byte) error { return empty().UnmarshalVT(b) }}
}

func codecs() []codec {
	treq := request("typical", argID, argItem, argSite, argUser)
	lreq := request("list", argID)
	breq := request("blob", argBlob)
	ptresp, _ := pbTypical(typicalRequest())
	plresp, _ := pbList(&pb.ListRequest{Group: argID})
	pbresp, _ := pbBlob(&pb.BlobRequest{Data: argBlob})
	return []codec{
		ogdlCodec("msg=typical-request", treq),
		pbCodec("msg=typical-request", typicalRequest(), func() vtMessage { return new(pb.TypicalRequest) }),
		ogdlCodec("msg=typical-response", ogdlTypical(nil, treq)),
		pbCodec("msg=typical-response", ptresp, func() vtMessage { return new(pb.TypicalResponse) }),
		ogdlCodec("msg=list-response", ogdlList(nil, lreq)),
		pbCodec("msg=list-response", plresp, func() vtMessage { return new(pb.ListResponse) }),
		ogdlCodec("msg=blob-response", ogdlBlob(nil, breq)),
		pbCodec("msg=blob-response", pbresp, func() vtMessage { return new(pb.BlobResponse) }),
	}
}

func BenchmarkEncode(b *testing.B) {
	for _, c := range codecs() {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			var out []byte
			var err error
			for i := 0; i < b.N; i++ {
				if out, err = c.encode(); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(len(out)), "wire-B")
		})
	}
}

func BenchmarkDecode(b *testing.B) {
	for _, c := range codecs() {
		b.Run(c.name, func(b *testing.B) {
			in, err := c.encode()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := c.decode(in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
