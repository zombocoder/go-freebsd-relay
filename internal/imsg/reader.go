package imsg

import (
	"errors"
	"io"
)

// Reader splits a byte stream into messages using a fixed MaxSize buffer.
type Reader struct {
	r   io.Reader
	buf [MaxSize]byte
	n   int // valid bytes in buf
}

// NewReader returns a Reader reading from r.
func NewReader(r io.Reader) *Reader { return &Reader{r: r} }

// Next returns the next message. It returns io.EOF at a clean end of
// stream, io.ErrUnexpectedEOF if the stream ends inside a message, and an
// error wrapping ErrMalformed for an invalid header.
func (r *Reader) Next() (Message, error) {
	if err := r.fill(HeaderSize); err != nil {
		return Message{}, err
	}
	h, err := ParseHeader(r.buf[:HeaderSize])
	if err != nil {
		return Message{}, err
	}
	if err := r.fill(int(h.Len)); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return Message{}, err
	}
	m := Message{Header: h, Data: make([]byte, int(h.Len)-HeaderSize)}
	copy(m.Data, r.buf[HeaderSize:h.Len])
	r.n = copy(r.buf[:], r.buf[h.Len:r.n])
	return m, nil
}

// fill reads until at least want bytes are buffered. io.EOF is returned
// only when the buffer was empty.
func (r *Reader) fill(want int) error {
	for r.n < want {
		k, err := r.r.Read(r.buf[r.n:])
		r.n += k
		if r.n >= want {
			return nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) && r.n > 0 {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
	return nil
}
