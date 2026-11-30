package imsg

import (
	"bytes"
	"testing"
)

func FuzzReader(f *testing.F) {
	good, _ := Compose(8, 0, 0, []byte("payload"))
	f.Add(good)
	f.Add(good[:10])
	f.Add(append(good, good...))
	f.Fuzz(func(t *testing.T, b []byte) {
		r := NewReader(bytes.NewReader(b))
		for i := 0; i < 1000; i++ {
			m, err := r.Next()
			if err != nil {
				return
			}
			if int(m.Len) != HeaderSize+len(m.Data) || len(m.Data) > MaxSize-HeaderSize {
				t.Fatalf("inconsistent message: len=%d data=%d", m.Len, len(m.Data))
			}
		}
	})
}
