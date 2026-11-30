package artifacts

import (
	"bytes"
	"testing"
)

func FuzzManifestDecode(f *testing.F) {
	f.Add([]byte(`{"schema_version":1,"schema_version":2}`))
	f.Add([]byte(`{"artifacts":{}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > MaxManifestBytes+1 {
			t.Skip()
		}
		_, _ = Decode(bytes.NewReader(data))
	})
}
