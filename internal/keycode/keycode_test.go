package keycode

import "testing"

func TestMatchesRejectsShortInput(t *testing.T) {
	for _, input := range [][]byte{{}, {Q[0]}, {UP[0], UP[1]}} {
		if Matches(input, Q, UP) {
			t.Fatalf("Matches(%v, Q, UP) = true for incomplete input", input)
		}
	}
}
