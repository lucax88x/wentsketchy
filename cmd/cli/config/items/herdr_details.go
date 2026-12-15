package items

import (
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/internal/herdr"
)

// statusLabel heads status rows in detail menus.
const statusLabel = "Status"

const herdrOverflowTitle = "More Herdr agents"

// herdrDetails names a live agent and lists its details. Rows keep fixed
// positions; callers skip the empty ones.
func herdrDetails(address string, terminal herdr.Terminal) (string, [][2]string) {
	agent := terminal.Agent()
	title := terminal.Name
	if title == "" {
		title = agent.App + " — " + address
	}
	status := terminal.Status
	progress := ""
	if status.Progress != nil {
		progress = strconv.Itoa(*status.Progress) + "%"
	}
	workTitle := status.Title
	if workTitle == "" {
		workTitle = terminal.Title
	}
	return title, [][2]string{
		{"Agent", agent.App}, {"Address", address}, {"Machine", herdrMachine(address)}, {"Workspace/tab", agent.Where},
		{"Directory", agent.Cwd}, {statusLabel, herdrStatusText(agent.Status)},
		{"Title", workTitle}, {"Message", status.Msg}, {"Progress", progress}, {"Reason", status.Kind},
	}
}

// herdrListedDetails uses the list entry when an agent's details are unavailable.
func herdrListedDetails(agent herdr.Agent) [][2]string {
	return [][2]string{
		{"Agent", agent.App}, {"Address", agent.Address}, {"Machine", herdrMachine(agent.Address)},
		{"Workspace/tab", agent.Where}, {"Directory", agent.Cwd},
		{statusLabel, herdrStatusText(agent.Status)},
	}
}

func herdrMachine(address string) string {
	if prefix, _, remote := strings.Cut(address, "/"); remote {
		return prefix
	}
	return "This Mac"
}

// herdrLive reports whether Core returned details worth showing.
func herdrLive(terminal herdr.Terminal) bool {
	return terminal.State == "live" && terminal.Status != nil
}

func herdrStatusText(status string) string {
	return herdr.Label(status) + " (" + status + ")"
}
