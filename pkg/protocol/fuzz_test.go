package protocol

import (
	"bytes"
	"strings"
	"testing"
)

func FuzzBootstrapDecode(f *testing.F) {
	valid, _ := (Bootstrap{Version: Version, Token: strings.Repeat("a", 64)}).Encode()
	f.Add(valid)
	f.Add([]byte("invalid"))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ReadBootstrap(bytes.NewReader(data)) })
}

func FuzzExecutionFrame(f *testing.F) {
	f.Add([]byte(`{"type":"exit","state":"COMPLETED","exit_code":0,"truncated":false}`))
	f.Add([]byte(`{"type":"output","stdout":"hello"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > MaxBody+1 {
			t.Skip()
		}
		_, _ = DecodeExecutionEvent(data)
	})
}
