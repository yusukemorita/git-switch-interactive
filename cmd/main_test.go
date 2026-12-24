package main

import "testing"

func TestPromptLayoutReservesRowsForBothModes(t *testing.T) {
	if got := len(wrapPrompt(switchPrompt, 90)); got != 1 {
		t.Fatalf("switch prompt uses %d rows at 90 columns; want 1", got)
	}
	if got := len(wrapPrompt(deletePrompt, 90)); got != 2 {
		t.Fatalf("delete prompt uses %d rows at 90 columns; want 2", got)
	}
	if got := promptRows(90); got != 2 {
		t.Fatalf("reserved prompt area is %d rows at 90 columns; want 2", got)
	}

	for _, columns := range []int{20, 40, 80, 120, 240} {
		switchLines := wrapPrompt(switchPrompt, columns)
		deleteLines := wrapPrompt(deletePrompt, columns)
		reservedRows := promptRows(columns)

		if len(switchLines) > reservedRows || len(deleteLines) > reservedRows {
			t.Errorf("prompt rows exceed reserved area at %d columns: switch=%d delete=%d reserved=%d", columns, len(switchLines), len(deleteLines), reservedRows)
		}
		for _, lines := range [][]string{switchLines, deleteLines} {
			for _, line := range lines {
				if len(line) >= columns {
					t.Errorf("prompt line %q reaches the terminal edge at %d columns", line, columns)
				}
			}
		}
	}
}
