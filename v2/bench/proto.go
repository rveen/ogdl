package bench

import (
	"context"
	"errors"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"storj.io/drpc/drpcconn"
	"storj.io/drpc/drpcmux"
	"storj.io/drpc/drpcserver"

	"github.com/rveen/ogdl/v2/bench/pb"
)

// The functions, shared by every protobuf system.

func pbSmall(r *pb.SmallRequest) (*pb.SmallResponse, error) {
	if r.Id == "" {
		return nil, errors.New("no id")
	}
	return &pb.SmallResponse{Name: resName}, nil
}

func pbTypical(r *pb.TypicalRequest) (*pb.TypicalResponse, error) {
	return &pb.TypicalResponse{
		Id: r.Id, Item: r.Item, Site: r.Site, User: r.User,
		Status: resStatus, Created: resCreated, Carrier: resCarrier, Address: resAddress,
	}, nil
}

func pbList(r *pb.ListRequest) (*pb.ListResponse, error) {
	l := &pb.ListResponse{Records: make([]*pb.Record, listLen)}
	for i := range l.Records {
		l.Records[i] = &pb.Record{Id: r.Group, Name: recName, Role: recRole, City: recCity}
	}
	return l, nil
}

func pbBlob(r *pb.BlobRequest) (*pb.BlobResponse, error) {
	return &pb.BlobResponse{Data: r.Data}, nil
}

func readPBSmall(r *pb.SmallResponse, s *Sink) { s.Add(r.Name) }

func readPBTypical(r *pb.TypicalResponse, s *Sink) {
	s.Add(r.Id)
	s.Add(r.Item)
	s.Add(r.Site)
	s.Add(r.User)
	s.Add(r.Status)
	s.Add(r.Created)
	s.Add(r.Carrier)
	s.Add(r.Address)
}

func readPBList(r *pb.ListResponse, s *Sink) {
	for _, rec := range r.Records {
		s.Add(rec.Id)
		s.Add(rec.Name)
		s.Add(rec.Role)
		s.Add(rec.City)
	}
}

func readPBBlob(r *pb.BlobResponse, s *Sink) { s.Add(r.Data) }

// service implements the generated server interfaces of gRPC and dRPC.
type service struct{ pb.UnimplementedBenchServer }

func (service) Small(_ context.Context, r *pb.SmallRequest) (*pb.SmallResponse, error) {
	return pbSmall(r)
}
func (service) Typical(_ context.Context, r *pb.TypicalRequest) (*pb.TypicalResponse, error) {
	return pbTypical(r)
}
func (service) List(_ context.Context, r *pb.ListRequest) (*pb.ListResponse, error) {
	return pbList(r)
}
func (service) Blob(_ context.Context, r *pb.BlobRequest) (*pb.BlobResponse, error) {
	return pbBlob(r)
}

// gRPC, with its standard codec.

func serveGRPC(ln net.Listener) func() {
	srv := grpc.NewServer()
	pb.RegisterBenchServer(srv, service{})
	go srv.Serve(ln)
	return srv.Stop
}

type grpcClient struct {
	conn *grpc.ClientConn
	c    pb.BenchClient
}

func dialGRPC(addr string) (Client, error) {
	conn, err := grpc.NewClient("passthrough:///"+addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &grpcClient{conn, pb.NewBenchClient(conn)}, nil
}

func (c *grpcClient) Close() error { return c.conn.Close() }

func (c *grpcClient) Small(id string, s *Sink) error {
	r, err := c.c.Small(context.Background(), &pb.SmallRequest{Id: id})
	if err == nil {
		readPBSmall(r, s)
	}
	return err
}

func (c *grpcClient) Typical(id, item, site, user string, s *Sink) error {
	r, err := c.c.Typical(context.Background(), &pb.TypicalRequest{Id: id, Item: item, Site: site, User: user})
	if err == nil {
		readPBTypical(r, s)
	}
	return err
}

func (c *grpcClient) List(group string, s *Sink) error {
	r, err := c.c.List(context.Background(), &pb.ListRequest{Group: group})
	if err == nil {
		readPBList(r, s)
	}
	return err
}

func (c *grpcClient) Blob(data string, s *Sink) error {
	r, err := c.c.Blob(context.Background(), &pb.BlobRequest{Data: data})
	if err == nil {
		readPBBlob(r, s)
	}
	return err
}

// dRPC, with the vtprotobuf codec.

func serveDRPC(ln net.Listener) func() {
	mux := drpcmux.New()
	if err := pb.DRPCRegisterBench(mux, service{}); err != nil {
		panic(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go drpcserver.New(mux).Serve(ctx, ln)
	return cancel
}

type drpcClient struct {
	conn *drpcconn.Conn
	c    pb.DRPCBenchClient
}

func dialDRPC(addr string) (Client, error) {
	nc, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	conn := drpcconn.New(nc)
	return &drpcClient{conn, pb.NewDRPCBenchClient(conn)}, nil
}

func (c *drpcClient) Close() error { return c.conn.Close() }

func (c *drpcClient) Small(id string, s *Sink) error {
	r, err := c.c.Small(context.Background(), &pb.SmallRequest{Id: id})
	if err == nil {
		readPBSmall(r, s)
	}
	return err
}

func (c *drpcClient) Typical(id, item, site, user string, s *Sink) error {
	r, err := c.c.Typical(context.Background(), &pb.TypicalRequest{Id: id, Item: item, Site: site, User: user})
	if err == nil {
		readPBTypical(r, s)
	}
	return err
}

func (c *drpcClient) List(group string, s *Sink) error {
	r, err := c.c.List(context.Background(), &pb.ListRequest{Group: group})
	if err == nil {
		readPBList(r, s)
	}
	return err
}

func (c *drpcClient) Blob(data string, s *Sink) error {
	r, err := c.c.Blob(context.Background(), &pb.BlobRequest{Data: data})
	if err == nil {
		readPBBlob(r, s)
	}
	return err
}
