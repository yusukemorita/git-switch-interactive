package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yusukemorita/git-switch-interactive/internal/branchmenu"
	"github.com/yusukemorita/git-switch-interactive/internal/git"
)

func TestDrawBranchesRendersCompleteMenu(t *testing.T) {
	menu := branchmenu.New(git.Branch{Name: "main"}, []git.Branch{{Name: "topic"}})
	var output bytes.Buffer
	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	drawBranches(menu, false)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = oldStdout
	if _, err := output.ReadFrom(reader); err != nil {
		t.Fatal(err)
	}
	_ = reader.Close()

	want := fmt.Sprintf("press ENTER to switch to the selected branch, press \"d\" to select a branch for deletion.\n"+
		"%s   main (current)%s\n"+
		"%s>  topic%s\n",
		COLOUR_CURRENT_BRANCH, COLOUR_RESET, COLOUR_SELECTED_BRANCH, COLOUR_RESET)
	if output.String() != want {
		t.Fatalf("menu output differs:\n--- got ---\n%q\n--- want ---\n%q", output.String(), want)
	}
}

func TestCLIUnderPTY(t *testing.T) {
	binary := buildCLI(t)
	tests := []struct {
		name       string
		input      string
		wantBranch string
		wantExists bool
		wantOutput string
	}{
		{name: "switch branch", input: "\r", wantBranch: "topic", wantExists: true, wantOutput: "press ENTER to switch"},
		{name: "confirm deletion", input: "d\ry", wantBranch: "main", wantExists: false, wantOutput: "deleted branches: topic"},
		{name: "decline deletion", input: "d\rn", wantBranch: "main", wantExists: true, wantOutput: `Input does not match "y", ignoring`},
		{name: "quit", input: "q", wantBranch: "main", wantExists: true, wantOutput: "press ENTER to switch"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repo := makeTestRepository(t)
			output := runInPTY(t, repo, binary, testCase.input)
			if !strings.Contains(output, testCase.wantOutput) {
				t.Fatalf("output %q does not contain %q", output, testCase.wantOutput)
			}
			branch, err := exec.Command("git", "-C", repo, "branch", "--show-current").Output()
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(string(branch)); got != testCase.wantBranch {
				t.Fatalf("current branch = %q, want %q", got, testCase.wantBranch)
			}
			_, err = exec.Command("git", "-C", repo, "show-ref", "--verify", "--quiet", "refs/heads/topic").Output()
			if exists := err == nil; exists != testCase.wantExists {
				t.Fatalf("topic branch exists = %t, want %t (git error: %v)", exists, testCase.wantExists, err)
			}
		})
	}
}

func buildCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "git-switch-interactive")
	command := exec.Command("go", "build", "-o", binary, ".")
	command.Dir = "."
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	return binary
}

func makeTestRepository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	commands := [][]string{
		{"git", "init", "-b", "main"},
		{"git", "config", "user.name", "Test"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "commit", "--allow-empty", "-m", "initial"},
		{"git", "branch", "topic"},
	}
	for _, args := range commands {
		command := exec.Command(args[0], args[1:]...)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, output)
		}
	}
	return repo
}

func runInPTY(t *testing.T, repo, binary, input string) string {
	t.Helper()
	args := []string{"-q", "-c", binary, "/dev/null"}
	if runtime.GOOS == "darwin" {
		args = []string{"-q", "/dev/null", binary}
	}
	command := exec.Command("script", args...)
	command.Dir = repo
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var outputBuffer bytes.Buffer
	command.Stdout = &outputBuffer
	command.Stderr = &outputBuffer
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	for _, key := range input {
		if _, err := stdin.Write([]byte(string(key))); err != nil {
			t.Fatalf("send key: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = stdin.Close()
	err = command.Wait()
	output := outputBuffer.Bytes()
	if err != nil {
		t.Fatalf("CLI PTY run failed: %v\n%s", err, output)
	}
	return string(output)
}
