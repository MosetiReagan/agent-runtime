package execution

import "testing"

func TestStreamingPreservesSplitUTF8(t *testing.T) {
	offset := 0
	runeBytes := "🌱"
	buffer := &capBuffer{}
	buffer.Write([]byte("a" + runeBytes[:2]))
	if got := pendingOutput(buffer, "", &offset); got != "a" || offset != 1 {
		t.Fatalf("first output = %q, offset %d", got, offset)
	}
	buffer.Write([]byte(runeBytes[2:]))
	if got := pendingOutput(buffer, "", &offset); got != runeBytes {
		t.Fatalf("second output = %q", got)
	}
	if got := pendingOutput(nil, "a"+runeBytes+"\xe2", &offset); got != "�" {
		t.Fatalf("truncated final output = %q", got)
	}
}
