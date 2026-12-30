package bench

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"

	"github.com/rveen/ogdl/v2/bench/pb"
)

// Messages are framed as ogdlrf protocol 2 frames them: a length in four
// octets, most significant first, then the body. A request body begins with
// the function's name and a zero octet, a response body with a status octet
// (0 is success).

// message is what vtprotobuf generates.
type message interface {
	SizeVT() int
	MarshalToSizedBufferVT([]byte) (int, error)
	UnmarshalVT([]byte) error
}

// framed is one connection. Its buffers are reused from message to message;
// decoded strings are copies, so nothing refers to them afterwards.
type framed struct {
	c   net.Conn
	r   *bufio.Reader
	in  []byte
	out []byte
}

func newFramed(c net.Conn) *framed { return &framed{c: c, r: bufio.NewReader(c)} }

func (f *framed) read() ([]byte, error) {
	h, err := f.r.Peek(4)
	if err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint32(h))
	f.r.Discard(4)
	if n > 64<<20 {
		return nil, errors.New("message too large")
	}
	if cap(f.in) < n {
		f.in = make([]byte, n)
	}
	b := f.in[:n]
	_, err = io.ReadFull(f.r, b)
	return b, err
}

// write sends head, a terminator and m as one message, in one Write.
func (f *framed) write(head string, m message) error {
	n := len(head) + 1 + m.SizeVT()
	if cap(f.out) < 4+n {
		f.out = make([]byte, 4+n)
	}
	b := f.out[:4+n]
	binary.BigEndian.PutUint32(b, uint32(n))
	copy(b[4:], head)
	b[4+len(head)] = 0
	if _, err := m.MarshalToSizedBufferVT(b[4+len(head)+1:]); err != nil {
		return err
	}
	_, err := f.c.Write(b)
	return err
}

func splitName(b []byte) (name, body []byte, err error) {
	for i, c := range b {
		if c == 0 {
			return b[:i], b[i+1:], nil
		}
	}
	return nil, nil, errors.New("ill-formed request")
}

func acceptLoop(ln net.Listener, serve func(net.Conn)) func() {
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				serve(c)
			}()
		}
	}()
	return func() { ln.Close() }
}

// pbtcp: protocol buffers in these frames.

var pbRoutes = map[string]func([]byte) (message, error){
	"small": func(b []byte) (message, error) {
		var r pb.SmallRequest
		if err := r.UnmarshalVT(b); err != nil {
			return nil, err
		}
		return pbSmall(&r)
	},
	"typical": func(b []byte) (message, error) {
		var r pb.TypicalRequest
		if err := r.UnmarshalVT(b); err != nil {
			return nil, err
		}
		return pbTypical(&r)
	},
	"list": func(b []byte) (message, error) {
		var r pb.ListRequest
		if err := r.UnmarshalVT(b); err != nil {
			return nil, err
		}
		return pbList(&r)
	},
	"blob": func(b []byte) (message, error) {
		var r pb.BlobRequest
		if err := r.UnmarshalVT(b); err != nil {
			return nil, err
		}
		return pbBlob(&r)
	},
}

func servePB(ln net.Listener) func() {
	return acceptLoop(ln, func(c net.Conn) {
		f := newFramed(c)
		for {
			b, err := f.read()
			if err != nil {
				return
			}
			name, body, err := splitName(b)
			if err != nil {
				return
			}
			h := pbRoutes[string(name)]
			if h == nil {
				return
			}
			resp, err := h(body)
			if err != nil {
				return
			}
			if f.write("", resp) != nil {
				return
			}
		}
	})
}

type pbClient struct{ f *framed }

func dialPB(addr string) (Client, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &pbClient{newFramed(c)}, nil
}

func (c *pbClient) call(name string, req, resp message) error {
	if err := c.f.write(name, req); err != nil {
		return err
	}
	b, err := c.f.read()
	if err != nil {
		return err
	}
	if len(b) == 0 || b[0] != 0 {
		return errors.New("pbtcp: call failed")
	}
	return resp.UnmarshalVT(b[1:])
}

func (c *pbClient) Close() error { return c.f.c.Close() }

func (c *pbClient) Small(id string, s *Sink) error {
	var r pb.SmallResponse
	err := c.call("small", &pb.SmallRequest{Id: id}, &r)
	if err == nil {
		readPBSmall(&r, s)
	}
	return err
}

func (c *pbClient) Typical(id, item, site, user string, s *Sink) error {
	var r pb.TypicalResponse
	err := c.call("typical", &pb.TypicalRequest{Id: id, Item: item, Site: site, User: user}, &r)
	if err == nil {
		readPBTypical(&r, s)
	}
	return err
}

func (c *pbClient) List(group string, s *Sink) error {
	var r pb.ListResponse
	err := c.call("list", &pb.ListRequest{Group: group}, &r)
	if err == nil {
		readPBList(&r, s)
	}
	return err
}

func (c *pbClient) Blob(data string, s *Sink) error {
	var r pb.BlobResponse
	err := c.call("blob", &pb.BlobRequest{Data: data}, &r)
	if err == nil {
		readPBBlob(&r, s)
	}
	return err
}

// rawtcp: the floor. The frames of pbtcp, encoded once in advance and never
// decoded. Its clients report no strings.

func frame(head string, m message) []byte {
	var rec recorder
	f := &framed{c: &rec}
	if err := f.write(head, m); err != nil {
		panic(err)
	}
	return rec.b
}

// recorder is a connection that keeps what is written to it.
type recorder struct {
	net.Conn
	b []byte
}

func (r *recorder) Write(b []byte) (int, error) {
	r.b = append(r.b, b...)
	return len(b), nil
}

var rawRequests = map[string][]byte{
	"small":   frame("small", &pb.SmallRequest{Id: argID}),
	"typical": frame("typical", typicalRequest()),
	"list":    frame("list", &pb.ListRequest{Group: argID}),
	"blob":    frame("blob", &pb.BlobRequest{Data: argBlob}),
}

var rawResponses = func() map[string][]byte {
	m := map[string][]byte{}
	for name, req := range rawRequests {
		_, body, _ := splitName(req[4:])
		resp, err := pbRoutes[name](body)
		if err != nil {
			panic(err)
		}
		m[name] = frame("", resp)
	}
	return m
}()

func typicalRequest() *pb.TypicalRequest {
	return &pb.TypicalRequest{Id: argID, Item: argItem, Site: argSite, User: argUser}
}

func serveRaw(ln net.Listener) func() {
	return acceptLoop(ln, func(c net.Conn) {
		f := newFramed(c)
		for {
			b, err := f.read()
			if err != nil {
				return
			}
			name, _, err := splitName(b)
			if err != nil {
				return
			}
			if _, err := c.Write(rawResponses[string(name)]); err != nil {
				return
			}
		}
	})
}

type rawClient struct{ f *framed }

func dialRaw(addr string) (Client, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &rawClient{newFramed(c)}, nil
}

func (c *rawClient) call(name string, s *Sink) error {
	if _, err := c.f.c.Write(rawRequests[name]); err != nil {
		return err
	}
	b, err := c.f.read()
	s.N += len(b)
	return err
}

func (c *rawClient) Close() error                             { return c.f.c.Close() }
func (c *rawClient) Small(_ string, s *Sink) error            { return c.call("small", s) }
func (c *rawClient) Typical(_, _, _, _ string, s *Sink) error { return c.call("typical", s) }
func (c *rawClient) List(_ string, s *Sink) error             { return c.call("list", s) }
func (c *rawClient) Blob(_ string, s *Sink) error             { return c.call("blob", s) }
