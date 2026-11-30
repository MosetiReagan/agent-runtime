package execution

import (
	"testing"
	"unicode/utf8"
)

func FuzzGuestPath(f *testing.F) {
	for _, path := range []string{"workspace/file", "../escape", "/a//b", "a\x00b"} {
		f.Add(path)
	}
	f.Fuzz(func(t *testing.T, path string) {
		if len(path) > 8192 {
			t.Skip()
		}
		_, _ = guestPath(path)
	})
}

func FuzzStreamUTF8(f *testing.F) {
	f.Add([]byte("hello 🌍"))
	f.Add([]byte{0xf0, 0x9f})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		offset := 0
		for _, complete := range []bool{false, true} {
			text := consumeText(string(data), &offset, complete)
			if !utf8.ValidString(text) || offset > len(data) {
				t.Fatal("invalid UTF-8 stream boundary")
			}
		}
	})
}
