// Binnacle is a read-only terminal app for looking at an AWS account.
//
// This is a placeholder screen. The profile picker comes next.
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	hintStyle  = lipgloss.NewStyle().Faint(true)
)

// model holds the app's state. Empty for now.
type model struct{}

func (m model) Init() tea.Cmd { return nil }

// Update reacts to key presses. q or Ctrl+C quits.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

// View turns the state into text for the screen.
func (m model) View() string {
	return titleStyle.Render("Binnacle") + "\n" +
		"Nothing here yet. The profile picker comes next.\n\n" +
		hintStyle.Render("Press q to quit.") + "\n"
}

func main() {
	if _, err := tea.NewProgram(model{}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "binnacle:", err)
		os.Exit(1)
	}
}
