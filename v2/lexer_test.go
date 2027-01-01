package ogdl

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

const input = `network
  eth0
    ip   192.168.0.10
    mask 255.255.255.0
    gw   192.168.0.1
    title 'hola hola'

hostname crispin
description \
  some long text
  and some more.`

func TestLexer(t *testing.T) {
	lx := NewLexer(strings.NewReader(input))

	for {
		t, err := lx.NextToken()
		if t.Type == TokenEOF || err != nil {
			break
		}
		fmt.Printf("%v [%s]\n", t.StringType(), t.Value)
	}
}

// LF, CR and CR LF are equivalent (RFC 4.1): the same input gives the same
// tree, or the same error at the same position, whichever is used.
func TestBreakEquivalence(t *testing.T) {
	tests := []struct {
		in        string // written with LF
		want      string // canonical text, when err is nil
		err       error
		line, col int
	}{
		{in: "a\n  b\n\nc\n", want: "a\n  b\nc\n"},
		{in: "a \"x\n  y\"\nb", want: "a\n  \"x\\ny\"\nb\n"},
		{in: "# c\na", want: "a\n"},
		{in: "a \\\n  x\n\n  y\n\nb", want: "a\n  \"x\\n\\ny\"\nb\n"},

		{in: "a\n\x01b", err: ErrControlCharacter, line: 2, col: 1},
		{in: "a\n\xffb", err: ErrInvalidEncoding, line: 2, col: 1},
		{in: "\"a\n\x01b\"", err: ErrControlCharacter, line: 2, col: 1},
		{in: "\"a\n\xffb\"", err: ErrInvalidEncoding, line: 2, col: 1},
		{in: "# c\n\x01", err: ErrControlCharacter, line: 2, col: 1},
		{in: "a \\\n\x01", err: ErrControlCharacter, line: 2, col: 1},
		{in: "a \\\n  x\n\x01b", err: ErrControlCharacter, line: 3, col: 1},
		{in: "a \\\n  x\n\xffb", err: ErrInvalidEncoding, line: 3, col: 1},

		{in: "a\nb\n\"unterminated", err: ErrUnterminatedQuoted, line: 3, col: 1},
		{in: "a\n\n\"u", err: ErrUnterminatedQuoted, line: 3, col: 1},
		{in: "# c\n\"u", err: ErrUnterminatedQuoted, line: 2, col: 1},
		{in: "\"x\ny\"\n\"u", err: ErrUnterminatedQuoted, line: 3, col: 1},
		// The line that ends the block is pushed back and read again.
		{in: "a \\\n  x\n\nb\n\"u", err: ErrUnterminatedQuoted, line: 5, col: 1},
	}
	for _, tt := range tests {
		for _, br := range []string{"\n", "\r", "\r\n"} {
			in := strings.ReplaceAll(tt.in, "\n", br)
			g, err := ParseString(in)
			if tt.err == nil {
				if err != nil {
					t.Errorf("%q: %v", in, err)
				} else if got := g.Text(); got != tt.want {
					t.Errorf("%q: got %q, want %q", in, got, tt.want)
				}
				continue
			}
			var se *SyntaxError
			if !errors.Is(err, tt.err) || !errors.As(err, &se) {
				t.Errorf("%q: got error %v, want %v", in, err, tt.err)
			} else if se.Line != tt.line || se.Col != tt.col {
				t.Errorf("%q: error at %d:%d, want %d:%d", in, se.Line, se.Col, tt.line, tt.col)
			}
		}
	}
}

// Breaks of different forms may be mixed; LF CR is two breaks.
func TestMixedBreaks(t *testing.T) {
	_, err := ParseString("a\n\rb\r\n\r\"u")
	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 5 || se.Col != 1 {
		t.Errorf("got %v, want an error at 5:1", err)
	}
}

// failOnce returns data, then err once, then rest.
type failOnce struct {
	data, rest string
	err        error
}

func (f *failOnce) Read(p []byte) (int, error) {
	if f.data != "" {
		n := copy(p, f.data)
		f.data = f.data[n:]
		return n, nil
	}
	if f.err != nil {
		err := f.err
		f.err = nil
		return 0, err
	}
	if f.rest == "" {
		return 0, io.EOF
	}
	n := copy(p, f.rest)
	f.rest = f.rest[n:]
	return n, nil
}

func TestReadErrorAfterBreak(t *testing.T) {
	errRead := errors.New("read failed")
	for _, s := range []string{"a", "\"a", "a \\\n  x"} {
		for _, br := range []string{"\n", "\r", "\r\n"} {
			_, err := Parse(&failOnce{data: s + br, rest: "b\"", err: errRead})
			if !errors.Is(err, errRead) {
				t.Errorf("%q: got error %v, want %v", s+br, err, errRead)
			}
		}
	}
}

// MaxNameLength holds however the characters are written, and counts
// characters rather than bytes.
func TestMaxNameLength(t *testing.T) {
	const max = 4
	tests := []struct {
		name     string
		at, over string // exactly max characters, and one more
	}{
		{"word", `abcd`, `abcde`},
		{"quoted", `"abcd"`, `"abcde"`},
		{"quoted non-ASCII", `"éééé"`, `"ééééé"`},
		{"escapes", `"\n\t\\\""`, `"\n\t\\\"\n"`},
		{"breaks", "\"\n\n\n\n\"", "\"\n\n\n\n\n\""},
		{"CR breaks", "\"\r\r\r\r\"", "\"\r\r\r\r\r\""},
		{"block to EOS", "a \\\n  abcd", "a \\\n  abcde"},
		{"block to dedent", "a \\\n  abcd\nb", "a \\\n  abcde\nb"},
		{"block non-ASCII", "a \\\n  éééé\nb", "a \\\n  ééééé\nb"},
		{"block lines", "a \\\n  ab\n  c\nb", "a \\\n  ab\n  cd\nb"},
		{"block blank lines", "a \\\n  a\n\n  b\nb", "a \\\n  a\n\n\n  b\nb"},
		{"block deeper indentation", "a \\\n  a\n   b\nb", "a \\\n  a\n    b\nb"},
		{"block trailing blank lines", "a \\\n  abcd\n\n\nb", "a \\\n  abcde\n\n\nb"},
	}
	parse := func(s string) error {
		p, err := NewParser(strings.NewReader(s))
		if err != nil {
			return err
		}
		p.lx.MaxNameLength = max
		_, err = p.Parse()
		return err
	}
	for _, tt := range tests {
		if err := parse(tt.at); err != nil {
			t.Errorf("%s: %q at the limit: %v", tt.name, tt.at, err)
		}
		if err := parse(tt.over); !errors.Is(err, ErrNameTooLong) {
			t.Errorf("%s: %q over the limit: got error %v, want %v", tt.name, tt.over, err, ErrNameTooLong)
		}
	}
}
