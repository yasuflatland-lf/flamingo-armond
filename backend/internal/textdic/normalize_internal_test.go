package textdic

import "testing"

func TestNormalizeInput_KeepsInvalidUTF8Bytes(t *testing.T) {
	t.Parallel()

	input := "apple \xff\xfe"
	if got := normalizeInput(input); got != input {
		t.Errorf("normalizeInput(%q) = %q, want %q", input, got, input)
	}

	input = "\ufeff\ufeff\xff\xfe\u2028\r\n\r\n\ufeff"
	want := "\ufeff\xff\xfe\n\r\n\r\n\ufeff"
	if got := normalizeInput(input); got != want {
		t.Errorf("normalizeInput(%q) = %q, want %q", input, got, want)
	}
}
