package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	ENTER = "\r"
)

var ansiCSI = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")

func TestCLIListsEachBranch(t *testing.T) {
	binary := buildCLI(t)
	repo := makeTestRepository(t)
	output := runInPTY(t, repo, binary, "q", "")
	assertTerminalView(t, output, `
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		>  topic-a
		   topic-b
	`)
	assert.Equal(t, dedent(`
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		>  topic-a
		   topic-b
	`), normalizeTerminalOutput(output))
}

func TestCLIMovesCursorUpAndDown(t *testing.T) {
	binary := buildCLI(t)
	repo := makeTestRepository(t)
	steps := []struct {
		name     string
		key      rune
		expected string
	}{
		{
			name: "initial render",
			expected: dedent(`
				press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

				   main (current)
				>  topic-a
				   topic-b
			`),
		},
		{
			name: "j: topic-a → topic-b",
			key:  'j',
			expected: dedent(`
				press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

				   main (current)
				   topic-a
				>  topic-b
			`),
		},
		{
			name: "k: topic-b → topic-a",
			key:  'k',
			expected: dedent(`
				press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

				   main (current)
				>  topic-a
				   topic-b
			`),
		},
		{
			name: "j: topic-a → topic-b again",
			key:  'j',
			expected: dedent(`
				press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

				   main (current)
				   topic-a
				>  topic-b
			`),
		},
		{
			name: "k: topic-b → topic-a again",
			key:  'k',
			expected: dedent(`
				press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

				   main (current)
				>  topic-a
				   topic-b
			`),
		},
	}

	var input strings.Builder
	clearCounts := make([]int, 0, len(steps)-1)
	for i, step := range steps[1:] {
		input.WriteRune(step.key)
		clearCounts = append(clearCounts, (i+1)*2)
	}
	input.WriteRune('q')
	output := runInPTY(t, repo, binary, input.String(), "")

	gotViews := terminalViewsAfterRedraws(output, 90, clearCounts...)
	require.Len(t, gotViews, len(steps), "capture initial view and one full view after each cursor key")
	for i, step := range steps {
		assert.Equal(t, strings.TrimSuffix(step.expected, "\n"), gotViews[i], "full terminal view after %s", step.name)
	}
	assert.Equal(t, 8, strings.Count(output, "\033[2K"), "navigation should clear only the old and new branch rows")
	assert.NotContains(t, output, "\033[0B", "a zero-distance cursor move is interpreted as one line down")
}

func TestCLISwitchesBranch(t *testing.T) {
	binary := buildCLI(t)
	repo := makeTestRepository(t)
	output := runInPTY(t, repo, binary, "j"+ENTER, "")
	assertTerminalView(t, output, `
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		   topic-a
		>  topic-b
	`)
	assert.Equal(t, dedent(`
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		>  topic-a
		   topic-b
		   topic-a
		>  topic-b
	`), normalizeTerminalOutput(output))
	assertCurrentBranch(t, repo, "topic-b")
}

func TestCLIDeletesBranches(t *testing.T) {
	binary := buildCLI(t)
	repo := makeTestRepository(t)
	output := runInPTY(t, repo, binary, "djd"+ENTER+"y", "deleted branches: topic-a, topic-b")
	assertTerminalView(t, output, `
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		   main (current)
		 🗑️ topic-a
		>🗑️ topic-b
		Are you sure you want to delete the selected branches? [y/n]
		deleted branches: topic-a, topic-b
	`)
	assert.Equal(t, dedent(`
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		>  topic-a
		   topic-b
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		>🗑️ topic-a
		 🗑️ topic-a
		>  topic-b
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		>🗑️ topic-b
		Are you sure you want to delete the selected branches? [y/n]
		deleted branches: topic-a, topic-b
	`), normalizeTerminalOutput(output))
	assert.Equal(t, 8, strings.Count(output, "\033[2K"), "navigation clears two rows and each deletion toggle clears the reserved prompt area and selected row")
	assertCurrentBranch(t, repo, "main")
	assertBranchExists(t, repo, "topic-a", false)
	assertBranchExists(t, repo, "topic-b", false)
}

func TestCLIDeletionPromptWrapKeepsBranchRowsAligned(t *testing.T) {
	binary := buildCLI(t)
	repo := makeTestRepository(t)
	output := runInPTY(t, repo, binary, "djq", "")

	assertTerminalView(t, output, `
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		   main (current)
		 🗑️ topic-a
		>  topic-b
	`)
	require.Equal(t, dedent(`
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		>  topic-a
		   topic-b
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		>🗑️ topic-a
		 🗑️ topic-a
		>  topic-b
	`), normalizeTerminalOutput(output))
	assert.Equal(t, 5, strings.Count(output, "\033[2K"), "toggle clears the reserved prompt area and selected row; navigation clears two branch rows")
	assert.Contains(t, output, "\033[5A", "redraw should return to the start of the wrapped prompt area")
}

func TestCLIDeclinesBranchDeletion(t *testing.T) {
	binary := buildCLI(t)
	repo := makeTestRepository(t)
	output := runInPTY(t, repo, binary, "d"+ENTER+"n", `Input does not match "y", ignoring`)
	assertTerminalView(t, output, `
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		   main (current)
		>🗑️ topic-a
		   topic-b
		Are you sure you want to delete the selected branches? [y/n]
		Input does not match "y", ignoring
	`)
	assert.Equal(t, dedent(`
		press ENTER to switch to the selected branch, press "d" to select a branch for deletion.

		   main (current)
		>  topic-a
		   topic-b
		press ENTER to delete the selected branches, press "d" to select/unselect a branch for
		deletion.
		>🗑️ topic-a
		Are you sure you want to delete the selected branches? [y/n]
		Input does not match "y", ignoring
	`), normalizeTerminalOutput(output))
	assertCurrentBranch(t, repo, "main")
	assertBranchExists(t, repo, "topic-a", true)
}

func normalizeTerminalOutput(output string) string {
	output = restoreExpectUTF8(output)
	output = ansiCSI.ReplaceAllString(output, "")
	output = strings.TrimSuffix(output, "^D\b\b")
	return strings.ReplaceAll(output, "\r\n", "\n")
}

func terminalViewsAfterRedraws(output string, columns int, clearCounts ...int) []string {
	views, _ := terminalOutputViews(output, columns, clearCounts...)
	return views
}

func terminalViewAtEnd(output string, columns int) string {
	_, view := terminalOutputViews(output, columns)
	return view
}

func terminalOutputViews(output string, columns int, clearCounts ...int) ([]string, string) {
	output = restoreExpectUTF8(output)
	const rows = 24
	screen := make([][]string, rows)
	for row := range screen {
		screen[row] = make([]string, columns)
	}
	cursorRow, cursorColumn := 0, 0
	clears, nextClearTarget := 0, 0
	views := make([]string, 0, len(clearCounts)+1)
	initialCaptured := false
	data := []byte(output)

	for i := 0; i < len(data); {
		if data[i] == 0x1b && i+1 < len(data) && data[i+1] == '[' {
			end := i + 2
			for end < len(data) && (data[end] < 0x40 || data[end] > 0x7e) {
				end++
			}
			if end == len(data) {
				break
			}
			parameters := string(data[i+2 : end])
			amount, err := strconv.Atoi(parameters)
			if err != nil || amount == 0 {
				amount = 1
			}
			command := data[end]
			if !initialCaptured && (command == 'A' || command == 'B' || command == 'K') {
				views = append(views, terminalView(screen))
				initialCaptured = true
			}
			switch command {
			case 'A':
				cursorRow = max(0, cursorRow-amount)
			case 'B':
				cursorRow = min(rows-1, cursorRow+amount)
			case 'K':
				if parameters == "2" {
					clear(screen[cursorRow])
					clears++
				}
			}
			i = end + 1
			continue
		}

		character, size := utf8.DecodeRune(data[i:])
		i += size
		switch character {
		case '\r':
			cursorColumn = 0
		case '\n':
			cursorRow = min(rows-1, cursorRow+1)
			if nextClearTarget < len(clearCounts) && clears == clearCounts[nextClearTarget] {
				views = append(views, terminalView(screen))
				nextClearTarget++
			}
		case '\b':
			cursorColumn = max(0, cursorColumn-1)
		default:
			if unicode.Is(unicode.Mn, character) && cursorColumn > 0 {
				previousColumn := cursorColumn - 1
				if screen[cursorRow][previousColumn] == "" && previousColumn > 0 {
					previousColumn--
				}
				screen[cursorRow][previousColumn] += string(character)
				continue
			}
			if cursorRow < rows && cursorColumn < columns {
				screen[cursorRow][cursorColumn] = string(character)
				if character >= 0x1f000 {
					cursorColumn += 2
				} else {
					cursorColumn++
				}
			}
		}
	}
	return views, terminalView(screen)
}

func assertTerminalView(t *testing.T, output, expected string) {
	t.Helper()
	assert.Equal(t, strings.TrimSuffix(dedent(expected), "\n"), terminalViewAtEnd(output, 90))
}

func terminalView(screen [][]string) string {
	lastRow := len(screen) - 1
	for lastRow >= 0 && strings.TrimSpace(strings.Join(screen[lastRow], "")) == "" {
		lastRow--
	}
	lines := make([]string, lastRow+1)
	for row := 0; row <= lastRow; row++ {
		lines[row] = strings.TrimRight(strings.Join(screen[row], ""), " ")
	}
	return strings.Join(lines, "\n")
}

func restoreExpectUTF8(output string) string {
	restored := make([]byte, 0, len(output))
	for _, char := range output {
		if char >= 0x80 && char <= 0xff {
			restored = append(restored, byte(char))
		} else {
			restored = utf8.AppendRune(restored, char)
		}
	}
	return string(restored)
}

func dedent(text string) string {
	text = strings.TrimPrefix(text, "\n")
	lines := strings.Split(text, "\n")
	indent := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		leadingWhitespace := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent == -1 || leadingWhitespace < indent {
			indent = leadingWhitespace
		}
	}
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			lines[i] = ""
			continue
		}
		lines[i] = line[indent:]
	}
	return strings.Join(lines, "\n")
}

func buildCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "git-switch-interactive")
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	command := exec.Command("go", "build", "-o", binary, "./cmd")
	command.Dir = repoRoot
	output, err := command.CombinedOutput()
	require.NoError(t, err, "build CLI:\n%s", output)
	return binary
}

func makeTestRepository(t *testing.T) string {
	return makeTestRepositoryWithBranches(t, "topic-a", "topic-b")
}

func makeTestRepositoryWithBranches(t *testing.T, branchNames ...string) string {
	t.Helper()
	repo := t.TempDir()
	commands := [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.com"},
		{"commit", "--allow-empty", "-m", "initial", "--date", "2020-01-01T00:00:00Z"},
	}
	for _, args := range commands {
		runGitCommand(t, repo, args...)
	}
	for i, branchName := range branchNames {
		commands := [][]string{
			{"branch", branchName},
			{"switch", branchName},
		}
		for _, args := range commands {
			runGitCommand(t, repo, args...)
		}
		commitDate := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, len(branchNames)-i).Format(time.RFC3339)
		command := exec.Command("git", "commit", "--allow-empty", "-m", "branch commit")
		command.Dir = repo
		command.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+commitDate, "GIT_COMMITTER_DATE="+commitDate)
		output, err := command.CombinedOutput()
		require.NoError(t, err, "create commit for %s:\n%s", branchName, output)
		runGitCommand(t, repo, "switch", "main")
	}
	return repo
}

func runGitCommand(t *testing.T, repo string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = repo
	output, err := command.CombinedOutput()
	require.NoError(t, err, "%v:\n%s", args, output)
}

func assertCurrentBranch(t *testing.T, repo, want string) {
	t.Helper()
	currentBranch, err := exec.Command("git", "-C", repo, "branch", "--show-current").Output()
	require.NoError(t, err)
	assert.Equal(t, want, strings.TrimSpace(string(currentBranch)))
}

func assertBranchExists(t *testing.T, repo, branch string, want bool) {
	t.Helper()
	_, err := exec.Command("git", "-C", repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch).Output()
	assert.Equal(t, want, err == nil, "%s branch presence (git error: %v)", branch, err)
}

func runInPTY(t *testing.T, repo, binary, input, completionOutput string) string {
	t.Helper()
	if runtime.GOOS == "darwin" {
		return runInExpect(t, repo, binary, input, completionOutput)
	}
	args := []string{"-q", "-c", "stty columns 90; exec '" + strings.ReplaceAll(binary, "'", "'\\''") + "'", "/dev/null"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "script", args...)
	command.Dir = repo
	stdin, err := command.StdinPipe()
	require.NoError(t, err)
	stdoutReader, stdoutWriter := io.Pipe()
	command.Stdout = stdoutWriter
	var stderr bytes.Buffer
	command.Stderr = &stderr
	require.NoError(t, command.Start())
	output := &bytes.Buffer{}
	reader := bufio.NewReader(stdoutReader)
	for !strings.Contains(output.String(), "   topic-b") {
		line, err := reader.ReadString('\n')
		output.WriteString(line)
		if err != nil {
			_ = command.Process.Kill()
			_ = command.Wait()
			require.NoError(t, err, "CLI did not render its initial menu:\n%s\n%s", output, stderr.String())
		}
	}
	time.Sleep(50 * time.Millisecond)
	redrawCount := 0
	for _, key := range input {
		_, err := stdin.Write([]byte(string(key)))
		require.NoError(t, err, "send key %q; output:\n%s\nstderr:\n%s", key, output, stderr.String())
		if strings.ContainsRune("djk", key) {
			redrawCount++
			readPTYOutputUntilCount(t, reader, output, "\033[2K", redrawCount*2, &stderr)
			time.Sleep(50 * time.Millisecond)
		}
		if string(key) == ENTER && strings.Contains(input, "d") {
			readPTYOutputUntil(t, reader, output, "Are you sure you want to delete", &stderr)
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if strings.Contains(input, "d") {
		readPTYOutputUntil(t, reader, output, completionOutput, &stderr)
	}
	require.NoError(t, stdin.Close())
	readOutputDone := make(chan error, 1)
	go func() {
		_, err := output.ReadFrom(reader)
		readOutputDone <- err
	}()
	err = command.Wait()
	require.NoError(t, stdoutWriter.Close())
	require.NoError(t, <-readOutputDone)
	require.NoError(t, err, "CLI PTY run failed:\n%s\n%s", output, stderr.String())
	return output.String()
}

func runInExpect(t *testing.T, repo, binary, input, completionOutput string) string {
	t.Helper()
	var script strings.Builder
	script.WriteString("set timeout 10\nencoding system utf-8\nlog_user 1\nspawn -noecho /bin/sh -c {stty columns 90; exec ")
	script.WriteString(strings.ReplaceAll(binary, "}", "\\}"))
	script.WriteString("}\nexpect -ex [binary format H* \"3e2020746f7069632d61\"]\n")
	script.WriteString("expect -ex [binary format H* \"202020746f7069632d62\"]\n")
	for _, key := range input {
		script.WriteString("send -- [binary format H* \"")
		script.WriteString(hex.EncodeToString([]byte(string(key))))
		script.WriteString("\"]\n")
		if strings.ContainsRune("djk", key) {
			// Wait for exactly the two rows each navigation or deletion toggle redraws.
			script.WriteString("expect -ex [binary format H* \"1b5b324b\"]\n")
			script.WriteString("expect -ex [binary format H* \"1b5b324b\"]\n")
		}
		if string(key) == ENTER && strings.Contains(input, "d") {
			script.WriteString("expect -ex {Are you sure you want to delete}\n")
		}
		script.WriteString("after 50\n")
	}
	if completionOutput != "" {
		script.WriteString("expect -ex [binary format H* \"")
		script.WriteString(hex.EncodeToString([]byte(completionOutput)))
		script.WriteString("\"]\n")
	}
	script.WriteString("expect eof\n")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "expect", "-c", script.String())
	command.Dir = repo
	output, err := command.CombinedOutput()
	require.NoError(t, err, "CLI expect run failed:\n%s", output)
	return string(output)
}

func readPTYOutputUntil(t *testing.T, reader *bufio.Reader, output *bytes.Buffer, marker string, stderr *bytes.Buffer) {
	t.Helper()
	for !strings.Contains(output.String(), marker) {
		line, err := reader.ReadString('\n')
		output.WriteString(line)
		require.NoError(t, err, "CLI output did not contain %q:\n%s\n%s", marker, output, stderr.String())
	}
}

func readPTYOutputUntilCount(t *testing.T, reader *bufio.Reader, output *bytes.Buffer, marker string, count int, stderr *bytes.Buffer) {
	t.Helper()
	for strings.Count(output.String(), marker) < count {
		line, err := reader.ReadString('\n')
		output.WriteString(line)
		require.NoError(t, err, "CLI output did not contain %q %d times:\n%s\n%s", marker, count, output, stderr.String())
	}
}
