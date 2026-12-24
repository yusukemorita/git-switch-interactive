package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yusukemorita/git-switch-interactive/internal/branchmenu"
	"github.com/yusukemorita/git-switch-interactive/internal/git"
)

func TestDrawBranchesRendersCompleteMenu(t *testing.T) {
	menu := branchmenu.New(git.Branch{Name: "main"}, []git.Branch{{Name: "topic"}})
	var output bytes.Buffer
	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = writer
	drawBranches(menu, false)
	require.NoError(t, writer.Close())
	os.Stdout = oldStdout
	_, err = output.ReadFrom(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())

	want := fmt.Sprintf("press ENTER to switch to the selected branch, press \"d\" to select a branch for deletion.\n"+
		"%s   main (current)%s\n"+
		"%s>  topic%s\n",
		COLOUR_CURRENT_BRANCH, COLOUR_RESET, COLOUR_SELECTED_BRANCH, COLOUR_RESET)
	assert.Equal(t, want, output.String(), "complete rendered menu")
}

func TestCLIUnderPTY(t *testing.T) {
	binary := buildCLI(t)
	initialMenuOutput := fmt.Sprintf("press ENTER to switch to the selected branch, press \"d\" to select a branch for deletion.\r\n"+
		"%s   main (current)%s\r\n"+
		"%s>  topic%s\r\n",
		COLOUR_CURRENT_BRANCH, COLOUR_RESET, COLOUR_SELECTED_BRANCH, COLOUR_RESET)
	deletionMenuOutput := fmt.Sprintf("\033[3Apress ENTER to delete the selected branches, press \"d\" to select/unselect a branch for deletion.\r\n"+
		"%s   main (current)%s\r\n"+
		"%s>🗑️ topic%s\r\n",
		COLOUR_CURRENT_BRANCH, COLOUR_RESET, COLOUR_SELECTED_BRANCH, COLOUR_RESET)
	tests := []struct {
		name             string
		input            string
		wantBranch       string
		wantExists       bool
		wantOutput       string
		completionOutput string
	}{
		{
			name: "switch branch", input: "\r", wantBranch: "topic", wantExists: true,
			wantOutput: initialMenuOutput,
		},
		{
			name: "confirm deletion", input: "d\ry", wantBranch: "main", wantExists: false,
			wantOutput:       initialMenuOutput + deletionMenuOutput + "Are you sure you want to delete the selected branches? [y/n]\r\ndeleted branches: topic\r\n",
			completionOutput: "deleted branches: topic",
		},
		{
			name: "decline deletion", input: "d\rn", wantBranch: "main", wantExists: true,
			wantOutput:       initialMenuOutput + deletionMenuOutput + "Are you sure you want to delete the selected branches? [y/n]\r\nInput does not match \"y\", ignoring\r\n",
			completionOutput: `Input does not match "y", ignoring`,
		},
		{
			name: "quit", input: "q", wantBranch: "main", wantExists: true,
			wantOutput: initialMenuOutput,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repo := makeTestRepository(t)
			output := runInPTY(t, repo, binary, testCase.input, testCase.completionOutput)
			assert.Equal(t, testCase.wantOutput, output, "complete CLI output")
			branch, err := exec.Command("git", "-C", repo, "branch", "--show-current").Output()
			require.NoError(t, err)
			assert.Equal(t, testCase.wantBranch, strings.TrimSpace(string(branch)))
			_, err = exec.Command("git", "-C", repo, "show-ref", "--verify", "--quiet", "refs/heads/topic").Output()
			assert.Equal(t, testCase.wantExists, err == nil, "topic branch existence (git error: %v)", err)
		})
	}
}

func buildCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "git-switch-interactive")
	command := exec.Command("go", "build", "-o", binary, ".")
	command.Dir = "."
	output, err := command.CombinedOutput()
	require.NoError(t, err, "build CLI:\n%s", output)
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
		output, err := command.CombinedOutput()
		require.NoError(t, err, "%v:\n%s", args, output)
	}
	return repo
}

func runInPTY(t *testing.T, repo, binary, input, completionOutput string) string {
	t.Helper()
	args := []string{"-q", "-c", binary, "/dev/null"}
	if runtime.GOOS == "darwin" {
		args = []string{"-q", "/dev/null", binary}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "script", args...)
	command.Dir = repo
	stdin, err := command.StdinPipe()
	require.NoError(t, err)
	stdout, err := command.StdoutPipe()
	require.NoError(t, err)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	require.NoError(t, command.Start())
	output := &bytes.Buffer{}
	reader := bufio.NewReader(stdout)
	for !strings.Contains(output.String(), ">  topic") {
		line, err := reader.ReadString('\n')
		output.WriteString(line)
		if err != nil {
			_ = command.Process.Kill()
			_ = command.Wait()
			require.NoError(t, err, "CLI did not render its initial menu:\n%s\n%s", output, stderr.String())
		}
	}
	time.Sleep(50 * time.Millisecond)
	for _, key := range input {
		_, err := stdin.Write([]byte(string(key)))
		require.NoError(t, err, "send key %q", key)
		if key == 'd' {
			readPTYOutputUntil(t, reader, output, "\033[3A", &stderr)
			time.Sleep(50 * time.Millisecond)
		}
		if key == '\r' && strings.Contains(input, "d") {
			readPTYOutputUntil(t, reader, output, "Are you sure you want to delete", &stderr)
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if strings.Contains(input, "d") {
		readPTYOutputUntil(t, reader, output, completionOutput, &stderr)
	}
	require.NoError(t, stdin.Close())
	err = command.Wait()
	_, _ = output.ReadFrom(reader)
	require.NoError(t, err, "CLI PTY run failed:\n%s\n%s", output, stderr.String())
	return output.String()
}

func readPTYOutputUntil(t *testing.T, reader *bufio.Reader, output *bytes.Buffer, marker string, stderr *bytes.Buffer) {
	t.Helper()
	for !strings.Contains(output.String(), marker) {
		line, err := reader.ReadString('\n')
		output.WriteString(line)
		require.NoError(t, err, "CLI output did not contain %q:\n%s\n%s", marker, output, stderr.String())
	}
}
