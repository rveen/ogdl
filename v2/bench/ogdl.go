package bench

import (
	"fmt"
	"net"

	"github.com/rveen/ogdl/v2"
	"github.com/rveen/ogdl/v2/ogdlrf"
)

// Trees are built node by node and travel in binary: no OGDL text is parsed
// or written anywhere in this package.

// leaf is name with one child, value.
func leaf(name, value string) *ogdl.Node {
	return &ogdl.Node{Data: name, Out: []*ogdl.Node{{Data: value}}}
}

// request is the root of a call: the function's name, with its arguments
// below it.
func request(name string, args ...string) *ogdl.Node {
	f := &ogdl.Node{Data: name, Out: make([]*ogdl.Node, len(args))}
	for i, a := range args {
		f.Out[i] = &ogdl.Node{Data: a}
	}
	return &ogdl.Node{Out: []*ogdl.Node{f}}
}

// arg is argument i of a request.
func arg(req *ogdl.Node, i int) string { return req.N(0).N(i).ThisString() }

func ogdlSmall(_ net.Conn, req *ogdl.Node) *ogdl.Node {
	if arg(req, 0) == "" {
		return nil
	}
	return &ogdl.Node{Out: []*ogdl.Node{leaf("name", resName)}}
}

func ogdlTypical(_ net.Conn, req *ogdl.Node) *ogdl.Node {
	return &ogdl.Node{Out: []*ogdl.Node{
		leaf("id", arg(req, 0)),
		leaf("item", arg(req, 1)),
		leaf("site", arg(req, 2)),
		leaf("user", arg(req, 3)),
		leaf("status", resStatus),
		leaf("created", resCreated),
		leaf("carrier", resCarrier),
		leaf("address", resAddress),
	}}
}

func ogdlList(_ net.Conn, req *ogdl.Node) *ogdl.Node {
	id := arg(req, 0)
	r := &ogdl.Node{Out: make([]*ogdl.Node, listLen)}
	for i := range r.Out {
		r.Out[i] = &ogdl.Node{Data: "record", Out: []*ogdl.Node{
			leaf("id", id),
			leaf("name", recName),
			leaf("role", recRole),
			leaf("city", recCity),
		}}
	}
	return r
}

func ogdlBlob(_ net.Conn, req *ogdl.Node) *ogdl.Node {
	return &ogdl.Node{Out: []*ogdl.Node{leaf("data", arg(req, 0))}}
}

func readOGDLSmall(r *ogdl.Node, s *Sink) { s.Add(r.Node("name").String()) }

func readOGDLTypical(r *ogdl.Node, s *Sink) {
	s.Add(r.Node("id").String())
	s.Add(r.Node("item").String())
	s.Add(r.Node("site").String())
	s.Add(r.Node("user").String())
	s.Add(r.Node("status").String())
	s.Add(r.Node("created").String())
	s.Add(r.Node("carrier").String())
	s.Add(r.Node("address").String())
}

func readOGDLList(r *ogdl.Node, s *Sink) {
	for _, rec := range r.Out {
		s.Add(rec.Node("id").String())
		s.Add(rec.Node("name").String())
		s.Add(rec.Node("role").String())
		s.Add(rec.Node("city").String())
	}
}

func readOGDLBlob(r *ogdl.Node, s *Sink) { s.Add(r.Node("data").String()) }

func serveOGDL(ln net.Listener) func() {
	srv := &ogdlrf.Server{}
	srv.AddRoute("small", ogdlSmall)
	srv.AddRoute("typical", ogdlTypical)
	srv.AddRoute("list", ogdlList)
	srv.AddRoute("blob", ogdlBlob)
	go srv.ServeListener(ln)
	return func() { srv.Close() }
}

type ogdlClient struct{ c ogdlrf.Client }

func dialOGDL(addr string) (Client, error) { return &ogdlClient{ogdlrf.Client{Host: addr}}, nil }

func (c *ogdlClient) call(req *ogdl.Node, read func(*ogdl.Node, *Sink), s *Sink) error {
	r, err := c.c.Call(req)
	if err != nil {
		return err
	}
	if e := r.Node("error"); e != nil {
		return fmt.Errorf("ogdlrf: %s", e.String())
	}
	read(r, s)
	return nil
}

func (c *ogdlClient) Small(id string, s *Sink) error {
	return c.call(request("small", id), readOGDLSmall, s)
}

func (c *ogdlClient) Typical(id, item, site, user string, s *Sink) error {
	return c.call(request("typical", id, item, site, user), readOGDLTypical, s)
}

func (c *ogdlClient) List(group string, s *Sink) error {
	return c.call(request("list", group), readOGDLList, s)
}

func (c *ogdlClient) Blob(data string, s *Sink) error {
	return c.call(request("blob", data), readOGDLBlob, s)
}

func (c *ogdlClient) Close() error { return c.c.Close() }
