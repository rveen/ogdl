// Package vtcodec is the encoding dRPC's generated code uses: the
// vtprotobuf methods of the messages.
package vtcodec

import (
	"slices"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type vt interface {
	MarshalVT() ([]byte, error)
	UnmarshalVT([]byte) error
	SizeVT() int
	MarshalToSizedBufferVT([]byte) (int, error)
}

func Marshal(m interface{}) ([]byte, error)       { return m.(vt).MarshalVT() }
func Unmarshal(b []byte, m interface{}) error     { return m.(vt).UnmarshalVT(b) }
func JSONMarshal(m interface{}) ([]byte, error)   { return protojson.Marshal(m.(proto.Message)) }
func JSONUnmarshal(b []byte, m interface{}) error { return protojson.Unmarshal(b, m.(proto.Message)) }

// MarshalAppend appends the encoding of m to buf.
func MarshalAppend(buf []byte, m interface{}) ([]byte, error) {
	v := m.(vt)
	n, size := len(buf), v.SizeVT()
	buf = slices.Grow(buf, size)[:n+size]
	_, err := v.MarshalToSizedBufferVT(buf[n:])
	return buf, err
}
