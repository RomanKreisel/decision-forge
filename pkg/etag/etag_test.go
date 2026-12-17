package etag

import "testing"

func TestCompute_IsStableSHA256Hex(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := Compute([]byte("abc")); got != want {
		t.Errorf("Compute(abc) = %q, want %q", got, want)
	}
}
