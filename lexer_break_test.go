package ogdl

import (
	"strings"
	"testing"
)

// NL, CR and CR+NL are equivalent: the same input gives the same tree,
// whichever is used.
//
// want is written as by outline: '>' per level, '|' for NL, ';' after a node.
func TestBreakEquivalence(t *testing.T) {
	tests := []struct {
		name, in, want string // in is written with NL
	}{
		{"siblings", "a\nb\nc", "a;b;c;"},
		{"trailing break", "a\nb\n", "a;b;"},
		{"nesting", "a\n  b\n    c\n  d\ne", "a;>b;>>c;>d;e;"},
		{"several scalars", "a b\nc d\n", "a;>b;c;>d;"},
		{"blank lines", "a\n\n  \nb\n\n\nc", "a;b;c;"},
		{"comments", "# c\na # c\n  b\n# c\nd", "a;>b;d;"},
		{"after quoted", "'a b'\n  \"c\"\nd", "a b;>c;d;"},
		{"block", "a \\\n  x\n    y\n\n  z\nb", "a;>x|  y||z;b;"},
		{"block, trailing blank lines", "a \\\n  x\n\n\nb", "a;>x;b;"},
		{"block, leading blank line", "a \\\n\n  x\nb", "a;>|x;b;"},
		{"block to end of stream", "a \\\n  x\n  y\n", "a;>x|y;"},
		{"nested block", "a\n  b \\\n    x\n    y\n  c", "a;>b;>>x|y;>c;"},
	}
	for _, tt := range tests {
		for _, br := range []string{"\n", "\r\n", "\r"} {
			in := strings.ReplaceAll(tt.in, "\n", br)
			if got := outline(FromString(in), ""); got != tt.want {
				t.Errorf("%s: %q: got %q, want %q", tt.name, in, got, tt.want)
			}
		}
	}
}

// A CR alone in a quoted string is a newline, as NL is. CR+NL is kept as written.
func TestQuotedBreaks(t *testing.T) {
	for br, nl := range map[string]string{"\n": "|", "\r": "|", "\r\n": "\r|"} {
		for _, q := range []string{`"`, "'", "`"} {
			in := strings.ReplaceAll("a\n  "+q+"x\n    y"+q+"\nb", "\n", br)
			want := "a;>x" + nl + "  y;b;"
			if got := outline(FromString(in), ""); got != want {
				t.Errorf("%q: got %q, want %q", in, got, want)
			}
		}
	}
}

// A break may fall on any position of the lexer's buffer.
func TestBreakAtBufferEdge(t *testing.T) {
	for n := bufSize - 4; n <= bufSize+4; n++ {
		a := strings.Repeat("x", n)
		for _, br := range []string{"\n", "\r\n", "\r"} {
			if got := outline(FromString(a+br+"b"+br+"c"), ""); got != a+";b;c;" {
				t.Errorf("%d characters, break %q: wrong tree", n, br)
			}
		}
	}
}

func outline(g *Graph, indent string) string {
	s := ""
	for _, n := range g.Out {
		s += indent + strings.ReplaceAll(n.ThisString(), "\n", "|") + ";" + outline(n, indent+">")
	}
	return s
}
