package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/yusukemorita/git-switch-interactive/internal/branchmenu"
	"github.com/yusukemorita/git-switch-interactive/internal/git"
)

func TestDrawBranchesPrintsOriginalPromptOnce(t *testing.T) {
	menu := branchmenu.New(
		git.Branch{Name: "main"},
		[]git.Branch{{Name: "topic-a"}},
	)

	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	drawBranches(menu)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = oldStdout
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	if count := strings.Count(string(output), SWITCH_PROMPT); count != 1 {
		t.Fatalf("expected the original prompt once, got %d occurrences in %q", count, output)
	}
}

func TestToggleDeletionOnlyRedrawsSelectedBranchRow(t *testing.T) {
	menu := branchmenu.New(
		git.Branch{Name: "main"},
		[]git.Branch{{Name: "topic-a"}, {Name: "topic-b"}},
	)
	menu.SelectedForDelete = []git.Branch{{Name: "topic-b"}}

	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	toggleSelectedForDeletion(&menu)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = oldStdout
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	text := string(output)
	if strings.Contains(text, "press ENTER") {
		t.Fatalf("unchanged prompt was redrawn: %q", text)
	}
	if strings.Count(text, "\033[2K") != 1 {
		t.Fatalf("expected one branch row to be cleared, got %q", text)
	}
	if !strings.Contains(text, "topic-a") || strings.Contains(text, "topic-b") {
		t.Fatalf("expected only the selected branch row to be redrawn, got %q", text)
	}
}
