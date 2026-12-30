package ogdlrf

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rveen/ogdl/v2"
)

func tree(s string) *ogdl.Node {
	n, err := ogdl.ParseString(s)
	if err != nil {
		panic(err)
	}
	return n
}

// start runs a server with an "echo" route (answers "echo" and the request's
// second child) and returns its address.
func start(t *testing.T, protocol int) (string, *Server, *int64) {
	t.Helper()
	var calls int64
	s := &Server{Protocol: protocol}
	s.AddRoute("echo", func(_ net.Conn, req *ogdl.Node) *ogdl.Node {
		atomic.AddInt64(&calls, 1)
		return &ogdl.Node{Out: []*ogdl.Node{{Data: "echo", Out: []*ogdl.Node{req.N(1)}}}}
	})
	s.AddRoute("empty", func(net.Conn, *ogdl.Node) *ogdl.Node {
		atomic.AddInt64(&calls, 1)
		return nil
	})
	s.AddRoute("panic", func(net.Conn, *ogdl.Node) *ogdl.Node { panic("boom") })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	go s.ServeListener(ln)
	t.Cleanup(func() { s.Close() })
	return ln.Addr().String(), s, &calls
}

func TestCall(t *testing.T) {
	for _, p := range []int{1, 2} {
		addr, _, _ := start(t, p)
		c := &Client{Host: addr, Protocol: p, Timeout: 5 * time.Second}
		defer c.Close()

		for i := 0; i < 3; i++ { // the connection is kept between calls
			resp, err := c.Call(tree("echo\nhello"))
			if err != nil || resp.N(0).ThisString() != "echo" || resp.N(0).N(0).ThisString() != "hello" {
				t.Fatalf("protocol %d: %v, %v", p, resp, err)
			}
		}

		resp, err := c.Call(tree("nosuch"))
		if err != nil || resp.Text() != "error\n  notFound\n" {
			t.Errorf("protocol %d, unknown function: %q, %v", p, resp.Text(), err)
		}
		resp, err = c.Call(tree("panic"))
		if err != nil || resp.N(0).ThisString() != "error" {
			t.Errorf("protocol %d, panic: %v, %v", p, resp, err)
		}
		// Binary data passes through.
		req := &ogdl.Node{Out: []*ogdl.Node{{Data: "echo"}, {Data: []byte{0, 1, 2}}}}
		resp, err = c.Call(req)
		if b, ok := resp.N(0).N(0).Data.([]byte); err != nil || !ok || len(b) != 3 {
			t.Errorf("protocol %d, data: %v, %v", p, resp, err)
		}
	}
}

// An empty response is an error, and the request is not sent again.
func TestEmptyResponseNotRetried(t *testing.T) {
	addr, _, calls := start(t, 2)
	c := &Client{Host: addr}
	defer c.Close()
	c.Call(tree("echo\nx")) // keep a connection
	atomic.StoreInt64(calls, 0)
	if _, err := c.Call(tree("empty")); !errors.Is(err, ErrEmptyResponse) {
		t.Errorf("got %v, want ErrEmptyResponse", err)
	}
	if n := atomic.LoadInt64(calls); n != 1 {
		t.Errorf("the function ran %d times", n)
	}
}

// A message delivered in pieces is read whole (the reference implementation
// read the body with a single Read).
func TestSplitFrame(t *testing.T) {
	addr, _, _ := start(t, 2)
	nc, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	body, _ := tree("echo\nsplit").MarshalBinary()
	msg := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	msg = append(msg, body...)
	for _, b := range msg {
		nc.Write([]byte{b})
		time.Sleep(time.Millisecond)
	}
	nc.SetDeadline(time.Now().Add(5 * time.Second))
	var h [4]byte
	if _, err := io.ReadFull(nc, h[:]); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, binary.BigEndian.Uint32(h[:]))
	if _, err := io.ReadFull(nc, b); err != nil {
		t.Fatal(err)
	}
	resp, err := ogdl.ParseBinary(b)
	if err != nil || resp.N(0).N(0).ThisString() != "split" {
		t.Errorf("%v, %v", resp, err)
	}
}

func TestTooLarge(t *testing.T) {
	addr, _, _ := start(t, 2) // the server uses DefaultMaxMessage
	nc, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	nc.Write(binary.BigEndian.AppendUint32(nil, DefaultMaxMessage+1))
	nc.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := nc.Read(make([]byte, 1)); err == nil {
		t.Error("the server answered an oversized message instead of closing")
	}

	c := &Client{Host: addr, MaxMessage: 10}
	defer c.Close()
	if _, err := c.Call(tree("echo\nrequest-longer-than-ten-octets")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("client: got %v, want ErrTooLarge", err)
	}
}

// A kept connection the server closed is replaced, once.
func TestReconnect(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	s := &Server{}
	s.AddRoute("echo", func(_ net.Conn, req *ogdl.Node) *ogdl.Node { return tree("ok") })
	go s.ServeListener(ln)
	defer s.Close()

	c := &Client{Host: ln.Addr().String()}
	defer c.Close()
	if _, err := c.Call(tree("echo")); err != nil {
		t.Fatal(err)
	}
	c.k.c.Close() // as if the server had dropped it
	if resp, err := c.Call(tree("echo")); err != nil || resp.N(0).ThisString() != "ok" {
		t.Errorf("after the connection broke: %v, %v", resp, err)
	}
}

func TestConcurrentClient(t *testing.T) {
	addr, _, calls := start(t, 2)
	c := &Client{Host: addr}
	defer c.Close()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if resp, err := c.Call(tree("echo\nx")); err != nil || resp.N(0).N(0).ThisString() != "x" {
					t.Error(resp, err)
				}
			}
		}()
	}
	wg.Wait()
	if n := atomic.LoadInt64(calls); n != 200 {
		t.Errorf("%d calls served, want 200", n)
	}
}

func TestNoServer(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	c := &Client{Host: addr, Timeout: time.Second}
	if _, err := c.Call(tree("echo")); err == nil {
		t.Error("call without a server succeeded")
	}
}

// TestTemplateMember checks that a template reaches a remote function as
// $rf.name(args) (Client.Member), sending the request as v1 did: the function
// name with the arguments as its children, a path argument by its value.
func TestTemplateMember(t *testing.T) {
	srv := &Server{Protocol: 1}
	var got string
	srv.AddRoute("search", func(c net.Conn, req *ogdl.Node) *ogdl.Node {
		got = req.Out[0].Text()
		r := &ogdl.Node{}
		for _, a := range req.Out[0].Out {
			r.Add("hit-" + a.ThisString())
		}
		return r
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.ServeListener(ln)
	defer srv.Close()

	for _, v1 := range []bool{false, true} {
		got = ""
		ctx := ogdl.New(nil)
		ctx.Set("rf", &Client{Host: ln.Addr().String(), Timeout: time.Second, Protocol: 1})
		ctx.Add("R").Add("q").Add("adc")

		tp, err := ogdl.ParseTemplate("$(qq=rf.search(R.q, 'x'))$for(i,qq)[$i]$end")
		if v1 {
			tp, err = ogdl.ParseTemplateV1("$(qq=rf.search(R.q, 'x'))$for(i,qq)[$i]$end")
		}
		if err != nil {
			t.Fatal(err)
		}
		out, err := tp.Process(ctx)
		if err != nil {
			t.Fatalf("v1=%v: %v", v1, err)
		}
		if out != "[hit-adc][hit-x]" {
			t.Errorf("v1=%v: output %q (request %q)", v1, out, got)
		}
	}
}

// recorder is a connection that keeps each Write.
type recorder struct {
	net.Conn
	writes [][]byte
}

func (r *recorder) Write(b []byte) (int, error) {
	r.writes = append(r.writes, append([]byte(nil), b...))
	return len(b), nil
}

// The write buffer is reused: messages of any size, in any order and after a
// failed one, must each be sent whole, in one Write.
func TestWriteFrames(t *testing.T) {
	for _, protocol := range []int{1, 2} {
		rec := &recorder{}
		k := newConn(rec, protocol, 200000)
		for _, size := range []int{10, 1000, 3, 100000, 5, 0} {
			n := &ogdl.Node{Out: []*ogdl.Node{{Data: strings.Repeat("x", size)}}}
			want := n.Binary()
			if protocol == 2 {
				want = append([]byte{0, byte(len(want) >> 16), byte(len(want) >> 8), byte(len(want))}, want...)
			}
			if err := k.write(&ogdl.Node{Out: []*ogdl.Node{{Data: "bad\x00"}}}); err == nil {
				t.Fatal("a text with 0x00 was sent")
			}
			rec.writes = nil
			if err := k.write(n); err != nil {
				t.Fatal(err)
			}
			if len(rec.writes) != 1 || string(rec.writes[0]) != string(want) {
				t.Errorf("protocol %d, size %d: wrong frame", protocol, size)
			}
			if cap(k.buf) > maxKeptBuffer {
				t.Errorf("a buffer of %d octets was kept", cap(k.buf))
			}
		}
	}
}

// The read buffer is reused: a tree must not change when the next message is
// read, and messages of any size must be read whole.
func TestReadReuse(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	sizes := []int{10, 1000, 3, 100000, 5, 500}
	message := func(i int) *ogdl.Node {
		s := strings.Repeat(string(rune('a'+i)), sizes[i])
		return &ogdl.Node{Out: []*ogdl.Node{{Data: s}, {Data: []byte(s)}}}
	}
	go func() {
		w := newConn(client, 2, 0)
		for i := range sizes {
			w.write(message(i))
		}
	}()
	r := newConn(server, 2, 0)
	var got []*ogdl.Node
	for range sizes {
		n, err := r.read()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, n)
		if cap(r.in) > maxKeptBuffer {
			t.Errorf("a buffer of %d octets was kept", cap(r.in))
		}
	}
	for i, n := range got {
		if string(n.Binary()) != string(message(i).Binary()) {
			t.Errorf("message %d is wrong", i)
		}
	}
}
