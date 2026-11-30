package imsg

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestComposeParseRoundTrip(t *testing.T) {
	b, err := Compose(21, 7, 99, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != HeaderSize+5 {
		t.Fatalf("len = %d", len(b))
	}
	h, err := ParseHeader(b)
	if err != nil {
		t.Fatal(err)
	}
	if h != (Header{Type: 21, Len: 21, PeerID: 7, PID: 99}) {
		t.Fatalf("header = %+v", h)
	}
	if !bytes.Equal(b[HeaderSize:], []byte("hello")) {
		t.Fatal("payload mismatch")
	}
}

type oneByteReader struct{ r io.Reader }

func (o oneByteReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return o.r.Read(p[:1])
}

func frames(t *testing.T, payloads ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	for i, p := range payloads {
		b, err := Compose(uint32(i+1), 0, 0, []byte(p))
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
	}
	return buf.Bytes()
}

func TestReaderPartialReads(t *testing.T) {
	r := NewReader(oneByteReader{bytes.NewReader(frames(t, "a", "", "ccc"))})
	for i, want := range []string{"a", "", "ccc"} {
		m, err := r.Next()
		if err != nil {
			t.Fatalf("msg %d: %v", i, err)
		}
		if m.Type != uint32(i+1) || string(m.Data) != want {
			t.Fatalf("msg %d = %d %q", i, m.Type, m.Data)
		}
	}
	if _, err := r.Next(); err != io.EOF {
		t.Fatalf("after last message: %v, want io.EOF", err)
	}
}

func TestReaderDataIsCopy(t *testing.T) {
	r := NewReader(bytes.NewReader(frames(t, "abc", "xyz")))
	m1, _ := r.Next()
	_, _ = r.Next()
	if string(m1.Data) != "abc" {
		t.Fatalf("first payload overwritten: %q", m1.Data)
	}
}

func rawHeader(length uint16) []byte {
	b := make([]byte, HeaderSize)
	Header{Type: 1, Len: length}.Marshal(b)
	return b
}

func TestReaderRejectsShortLen(t *testing.T) {
	_, err := NewReader(bytes.NewReader(rawHeader(15))).Next()
	if !errors.Is(err, ErrMalformed) {
		t.Fatalf("err = %v, want ErrMalformed", err)
	}
}

func TestReaderRejectsOversize(t *testing.T) {
	_, err := NewReader(bytes.NewReader(rawHeader(20000))).Next()
	if !errors.Is(err, ErrMalformed) {
		t.Fatalf("err = %v, want ErrMalformed", err)
	}
}

func TestComposeTooLarge(t *testing.T) {
	if _, err := Compose(1, 0, 0, make([]byte, MaxSize-HeaderSize+1)); err == nil {
		t.Fatal("want error")
	}
	if _, err := Compose(1, 0, 0, make([]byte, MaxSize-HeaderSize)); err != nil {
		t.Fatalf("max size: %v", err)
	}
}

func TestReaderEOFMidMessage(t *testing.T) {
	b := frames(t, "abcdef")
	_, err := NewReader(bytes.NewReader(b[:len(b)-2])).Next()
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
	}
	_, err = NewReader(bytes.NewReader(b[:5])).Next()
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated header: err = %v", err)
	}
}
