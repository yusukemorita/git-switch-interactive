package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/pkg/term"
	"github.com/yusukemorita/git-switch-interactive/internal/branchmenu"
	"github.com/yusukemorita/git-switch-interactive/internal/git"
	"github.com/yusukemorita/git-switch-interactive/internal/keycode"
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

const (
	SWITCH_PROMPT = `press ENTER to switch to the selected branch, press "d" to select a branch for deletion.`
	DELETE_PROMPT = `press ENTER to delete the selected branches, press "d" to select/unselect a branch for deletion.`
)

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

	// Branch rows are kept to one terminal row so selection redraws can use
	// their logical row indexes. The prompt area reserves enough rows for either prompt.
	fmt.Print("\033[?7h")
	defer fmt.Print("\033[?7h")

	columns := terminalColumns()
	promptRows := promptAreaRows(columns)
	drawBranches(branchMenu, columns, promptRows)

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
			previous := branchMenu.SelectedBranch()
			branchMenu.CursorUp()
			redrawSelectedBranches(branchMenu, previous)
		}

		// move cursor down
		if keycode.Matches(input, keycode.DOWN, keycode.J) {
			previous := branchMenu.SelectedBranch()
			branchMenu.CursorDown()
			redrawSelectedBranches(branchMenu, previous)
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
			previous := branchMenu.SelectedBranch()
			wasDeleting := branchMenu.HasBranchesSelectedForDelete()
			branchMenu.ToggleCurrentForDelete()
			redrawDeletionState(branchMenu, previous, columns, promptRows, wasDeleting != branchMenu.HasBranchesSelectedForDelete())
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

func drawBranches(branchMenu branchmenu.BranchMenu, columns, promptRows int) {
	drawPrompt(branchMenu, columns, promptRows)
	fmt.Printf("%s   %s (current)%s\n", COLOUR_CURRENT_BRANCH, branchMenu.Current.Name, COLOUR_RESET)
	for i := range branchMenu.Others {
		fmt.Println(formatBranch(branchMenu, i))
	}
}

func drawPrompt(branchMenu branchmenu.BranchMenu, columns, promptRows int) {
	fmt.Print("\033[?7h")
	prompt := SWITCH_PROMPT
	if branchMenu.HasBranchesSelectedForDelete() {
		prompt = DELETE_PROMPT
	}
	fmt.Println(prompt)
	for row := wrappedRows(len(prompt), columns); row < promptRows; row++ {
		fmt.Println()
	}
	fmt.Print("\033[?7l")
}

func promptAreaRows(columns int) int {
	rows := wrappedRows(len(SWITCH_PROMPT), columns)
	if deleteRows := wrappedRows(len(DELETE_PROMPT), columns); deleteRows > rows {
		rows = deleteRows
	}
	return rows
}

func redrawDeletionState(branchMenu branchmenu.BranchMenu, previousBranch git.Branch, columns, promptRows int, promptChanged bool) {
	branchIndex := slices.Index(branchMenu.Others, previousBranch)
	if !promptChanged {
		redrawBranchRow(branchMenu, branchIndex)
		return
	}

	// Return to the top of the fixed-height prompt area without moving the
	// branch rows. This keeps the list anchored while the prompt text changes.
	fmt.Printf("\033[%dA", len(branchMenu.Others)+promptRows+1)
	for row := 0; row < promptRows; row++ {
		fmt.Print("\r\033[2K")
		if row+1 < promptRows {
			fmt.Print("\033[1B")
		}
	}
	if promptRows > 1 {
		fmt.Printf("\033[%dA", promptRows-1)
	}
	fmt.Print("\r")
	drawPrompt(branchMenu, columns, promptRows)
	fmt.Printf("\033[%dB\r", len(branchMenu.Others)+1)
	redrawBranchRow(branchMenu, branchIndex)
}

func wrappedRows(width, columns int) int {
	if columns < 1 {
		return 1
	}
	rows := (width + columns - 1) / columns
	if rows < 1 {
		return 1
	}
	return rows
}

func terminalColumns() int {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return 80
	}
	defer tty.Close()

	command := exec.Command("stty", "size")
	command.Stdin = tty
	output, err := command.Output()
	if err != nil {
		return 80
	}
	fields := strings.Fields(string(output))
	if len(fields) != 2 {
		return 80
	}
	columns, err := strconv.Atoi(fields[1])
	if err != nil || columns < 1 {
		return 80
	}
	return columns
}

// redrawSelectedBranches updates only the two rows whose selection marker changed.
// The terminal is left on the final branch row after each update.
func redrawSelectedBranches(branchMenu branchmenu.BranchMenu, previousBranch git.Branch) {
	previousIndex := slices.Index(branchMenu.Others, previousBranch)
	selectedIndex := slices.Index(branchMenu.Others, branchMenu.SelectedBranch())
	if previousIndex == selectedIndex {
		return
	}
	redrawBranchRow(branchMenu, previousIndex)
	redrawBranchRow(branchMenu, selectedIndex)
}

func redrawBranchRow(branchMenu branchmenu.BranchMenu, index int) {
	if index < 0 {
		return
	}
	// The cursor is on the blank row after the final branch because the menu
	// rows were printed with Println, so the last branch is one row up.
	linesUp := len(branchMenu.Others) - index
	if linesUp > 0 {
		fmt.Printf("\033[%dA", linesUp)
	}
	fmt.Printf("\r\033[2K%s", formatBranch(branchMenu, index))
	if linesUp > 0 {
		fmt.Printf("\r\033[%dB", linesUp)
	}
}

func formatBranch(branchMenu branchmenu.BranchMenu, index int) string {
	branch := branchMenu.Others[index]
	selected := branch == branchMenu.SelectedBranch()
	line := " "
	if selected {
		line = ">"
	}
	if slices.Contains(branchMenu.SelectedForDelete, branch) {
		line += "🗑️ "
	} else {
		line += "  "
	}
	line += branch.Name
	if selected {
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
