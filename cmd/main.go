package main

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/pkg/term"
	"github.com/yusukemorita/git-switch-interactive/internal/branchmenu"
	"github.com/yusukemorita/git-switch-interactive/internal/git"
	"github.com/yusukemorita/git-switch-interactive/internal/keycode"
	"golang.org/x/sys/unix"
)

const (
	COLOUR_RESET           = "\033[0m"
	COLOUR_SELECTED_BRANCH = "\033[34m" // blue
	COLOUR_CURRENT_BRANCH  = "\033[32m" // green
)

const HELP_TEXT = `
git-switch-interactive is an intuitive CLI tool that makes switching between
and deleting branches a breeze!
  
* Switch between branches
Use up/down arrow buttons (or k/j for vimmers) to move the cursor between branches.
Switch to the branch using ENTER.

* Delete multiple branches
Use d to select the branch with the cursor for deletion.
Delete all selected branches using ENTER.

`

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--help" {
		fmt.Print(HELP_TEXT)
		return
	}

	if len(os.Args) != 1 {
		fmt.Println("Unsupported arguments. Supported arguments: \"--help\"")
		return
	}

	currentBranch, otherBranches, err := git.ListBranches()
	if err != nil {
		log.Fatal(err.Error())
	}

	branchMenu := branchmenu.New(currentBranch, otherBranches)
	terminalColumns, err := getTerminalColumns()
	if err != nil {
		log.Fatal(err.Error())
	}

	drawBranches(branchMenu, terminalColumns)

	for {
		input, err := readInput()
		if err != nil {
			log.Fatal(err.Error())
		}

		// exit
		if keycode.Matches(input, keycode.ESCAPE, keycode.CONTROL_C, keycode.Q) {
			break
		}

		// move cursor up
		if keycode.Matches(input, keycode.UP, keycode.K) {
			previousIndex := branchMenu.CursorIndex()
			branchMenu.CursorUp()
			drawNavigation(branchMenu, previousIndex)
		}

		// move cursor down
		if keycode.Matches(input, keycode.DOWN, keycode.J) {
			previousIndex := branchMenu.CursorIndex()
			branchMenu.CursorDown()
			drawNavigation(branchMenu, previousIndex)
		}

		// switch branch
		if !branchMenu.HasBranchesSelectedForDelete() && keycode.Matches(input, keycode.ENTER) {
			err = git.Switch(branchMenu.SelectedBranch())
			if err != nil {
				log.Fatal(err.Error())
			}
			break
		}

		// select/unselect branch for deletion
		if keycode.Matches(input, keycode.D) {
			branchMenu.ToggleCurrentForDelete()
			drawPrompt(branchMenu, terminalColumns)
			drawSelectedRow(branchMenu)
		}

		// delete selected branches
		if branchMenu.HasBranchesSelectedForDelete() && keycode.Matches(input, keycode.ENTER) {
			fmt.Printf("Are you sure you want to delete the selected branches? [y/n]\n")

			input, err := readInput()
			if err != nil {
				log.Fatal(err.Error())
			}

			if keycode.Matches(input, keycode.Y) {
				var deletedBranchNames []string
				for _, branch := range branchMenu.SelectedForDelete {
					deletedBranchNames = append(deletedBranchNames, branch.Name)
					err = git.Delete(branch)
					if err != nil {
						log.Fatal(err.Error())
					}
				}

				fmt.Printf("deleted branches: %s\n", strings.Join(deletedBranchNames, ", "))
			} else {
				fmt.Println("Input does not match \"y\", ignoring")
			}
			break
		}
	}
}

const (
	switchPrompt = `press ENTER to switch to the selected branch, press "d" to select a branch for deletion.`
	deletePrompt = `press ENTER to delete the selected branches, press "d" to select/unselect a branch for deletion.`
)

func drawBranches(branchMenu branchmenu.BranchMenu, terminalColumns int) {
	drawPromptLines(branchMenu, terminalColumns, false)
	fmt.Printf("%s   %s (current)%s\n", COLOUR_CURRENT_BRANCH, branchMenu.Current.Name, COLOUR_RESET)
	for i := range branchMenu.Others {
		fmt.Println(branchRow(branchMenu, i))
	}
}

func drawPrompt(branchMenu branchmenu.BranchMenu, terminalColumns int) {
	// The prompt area reserves enough rows for either instruction at this width.
	fmt.Printf("\033[%dA", promptRows(terminalColumns)+len(branchMenu.Others)+1)
	drawPromptLines(branchMenu, terminalColumns, true)
	moveCursorDown(len(branchMenu.Others) + 1)
}

func drawPromptLines(branchMenu branchmenu.BranchMenu, terminalColumns int, clear bool) {
	lines := wrapPrompt(currentPrompt(branchMenu), terminalColumns)
	rows := promptRows(terminalColumns)
	for i := 0; i < rows; i++ {
		if clear {
			fmt.Print("\033[2K")
		}
		if i < len(lines) {
			fmt.Print(lines[i])
		}
		fmt.Println()
	}
}

func currentPrompt(branchMenu branchmenu.BranchMenu) string {
	if branchMenu.HasBranchesSelectedForDelete() {
		return deletePrompt
	}
	return switchPrompt
}

func promptRows(terminalColumns int) int {
	if terminalColumns < 2 {
		terminalColumns = 80
	}
	return max(len(wrapPrompt(switchPrompt, terminalColumns)), len(wrapPrompt(deletePrompt, terminalColumns)))
}

func wrapPrompt(prompt string, terminalColumns int) []string {
	if terminalColumns < 2 {
		terminalColumns = 80
	}
	columns := terminalColumns - 1
	words := strings.Fields(prompt)
	lines := make([]string, 0, (len(prompt)+columns-1)/columns)
	line := ""
	for _, word := range words {
		if len(word) > columns {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			for len(word) > columns {
				lines = append(lines, word[:columns])
				word = word[columns:]
			}
		}
		if line != "" && len(line)+1+len(word) > columns {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func drawNavigation(branchMenu branchmenu.BranchMenu, previousIndex int) {
	newIndex := branchMenu.CursorIndex()
	// The cursor starts below the menu. Move to the old branch row.
	fmt.Printf("\033[%dA", len(branchMenu.Others)-previousIndex)
	drawBranchRow(branchMenu, previousIndex)
	// After printing the old row, move to the new row without touching intervening rows.
	if newIndex > previousIndex {
		moveCursorDown(newIndex - previousIndex - 1)
	} else if newIndex < previousIndex {
		fmt.Printf("\033[%dA", previousIndex-newIndex+1)
	}
	drawBranchRow(branchMenu, newIndex)
	moveCursorDown(len(branchMenu.Others) - newIndex - 1)
}

func drawSelectedRow(branchMenu branchmenu.BranchMenu) {
	// Move directly from below the menu to the selected branch row.
	fmt.Printf("\033[%dA", len(branchMenu.Others)-branchMenu.CursorIndex())
	drawBranchRow(branchMenu, branchMenu.CursorIndex())
	moveCursorDown(len(branchMenu.Others) - branchMenu.CursorIndex() - 1)
}

func moveCursorDown(lines int) {
	if lines > 0 {
		fmt.Printf("\033[%dB", lines)
	}
}

func drawBranchRow(branchMenu branchmenu.BranchMenu, index int) {
	fmt.Printf("\033[2K%s\n", branchRow(branchMenu, index))
}

func branchRow(branchMenu branchmenu.BranchMenu, index int) string {
	branch := branchMenu.Others[index]
	line := " "
	if index == branchMenu.CursorIndex() {
		line = ">"
	}

	if slices.Contains(branchMenu.SelectedForDelete, branch) {
		line += "🗑️ "
	} else {
		line += "  "
	}

	line += branch.Name

	if index == branchMenu.CursorIndex() {
		line = fmt.Sprintf("%s%s%s", COLOUR_SELECTED_BRANCH, line, COLOUR_RESET)
	}

	return line
}

func readInput() ([]byte, error) {
	terminal, err := term.Open("/dev/tty")
	if err != nil {
		log.Fatal(err.Error())
	}

	err = terminal.SetRaw()
	if err != nil {
		log.Fatal(err.Error())
	}

	readBytes := make([]byte, 3)
	_, err = terminal.Read(readBytes)
	if err != nil {
		log.Fatal(err)
	}

	err = terminal.Restore()
	if err != nil {
		log.Fatal(err)
	}
	terminal.Close()

	return readBytes, nil
}

func getTerminalColumns() (int, error) {
	terminal, err := os.Open("/dev/tty")
	if err != nil {
		return 0, fmt.Errorf("open terminal size: %w", err)
	}
	defer terminal.Close()

	window, err := unix.IoctlGetWinsize(int(terminal.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, fmt.Errorf("read terminal size: %w", err)
	}
	if window.Col == 0 {
		return 80, nil
	}
	return int(window.Col), nil
}
