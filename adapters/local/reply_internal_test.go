package local

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// stream is a source of bytes that never ends: every byte is 'a', but the byte at newline, counted
// from zero, which is a line feed. It counts the bytes read from it in n.
type stream struct {
	newline, n int64
}

func (s *stream) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
		if s.n == s.newline {
			p[i] = '\n'
		}
		s.n++
	}
	return len(p), nil
}

// TestAReplyIsReadAtMostOneBytePastMaxReply reads replies from sources that never end: a reply of
// exactly MaxReply bytes and its line feed is read whole, and one a byte longer is too long; either
// way, no more than MaxReply bytes and one is read from the source, so a client stops at once,
// whatever follows.
func TestAReplyIsReadAtMostOneBytePastMaxReply(t *testing.T) {
	t.Parallel()
	const most = MaxReply + 1
	s := &stream{newline: -1}
	if line, tooLong, err := readReply(s); line != nil || !tooLong || err != nil {
		t.Fatalf("a reply that never ends: got %d bytes, too long %t, %v", len(line), tooLong, err)
	}
	if s.n != most {
		t.Fatalf("a reply that never ends: read %d bytes, want %d", s.n, most)
	}
	s = &stream{newline: MaxReply}
	line, tooLong, err := readReply(s)
	if !bytes.Equal(line, bytes.Repeat([]byte{'a'}, MaxReply)) || tooLong || err != nil {
		t.Fatalf("a reply of %d bytes and more after it: got %d bytes, too long %t, %v", MaxReply, len(line), tooLong, err)
	}
	if s.n != most {
		t.Fatalf("a reply of %d bytes and more after it: read %d bytes, want %d", MaxReply, s.n, most)
	}
	s = &stream{newline: most}
	if line, tooLong, err := readReply(s); line != nil || !tooLong || err != nil {
		t.Fatalf("a reply of %d bytes: got %d bytes, too long %t, %v", most, len(line), tooLong, err)
	}
	if s.n != most {
		t.Fatalf("a reply of %d bytes: read %d bytes, want %d", most, s.n, most)
	}
	if line, tooLong, err := readReply(bytes.NewReader([]byte("ab"))); line != nil || tooLong || !errors.Is(err, io.EOF) {
		t.Fatalf("a reply with no line feed that ends: got %d bytes, too long %t, %v, want %v", len(line), tooLong, err, io.EOF)
	}
}
