package keycode

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMatchesRejectsShortInput(t *testing.T) {
	for _, input := range [][]byte{{}, {Q[0]}, {UP[0], UP[1]}} {
		assert.False(t, Matches(input, Q, UP), "incomplete input %v must not match", input)
	}
}
