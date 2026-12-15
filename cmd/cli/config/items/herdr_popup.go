package items

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/herdr"
)

// Popup handles a fresh callback; visibility and item existence belong to SketchyBar.
func (item *HerdrItem) Popup(ctx context.Context, action, target string) error {
	request, err := parseHerdrPopup(action, target)
	if err != nil {
		return err
	}
	host := request.host
	loading, err := herdrLoadingRequest(request)
	if err != nil {
		return err
	}
	loading.inventory = item.barState
	loading.prepare = func(batches Batches, existing []string) Batches {
		for _, name := range existing {
			if name != host && isHerdrHost(name) {
				batches = herdrPopup(name).close(batches)
			}
		}
		return batches
	}
	return herdrPopup(host).load(ctx, item.sketchybar, herdr.WithLock, loading, func(ctx context.Context) (Batches, error) {
		return item.popupBatches(ctx, request)
	})
}

func isHerdrHost(name string) bool {
	return name == herdrOverflow || strings.HasPrefix(name, "herdr.group.") && strings.Count(name, ".") == 2 ||
		strings.HasPrefix(name, "herdr.agent.") && strings.Count(name, ".") == 2
}

func herdrLoadingRequest(request herdrPopupRequest) (popupLoadRequest, error) {
	closeScript, err := herdrScript(popupCloseAction, herdrCloseTarget(request.host, request.address))
	if err != nil {
		return popupLoadRequest{}, err
	}
	loading := popupLoadRequest{action: request.action, title: "Agent details", closeScript: closeScript, requireHost: true}
	if request.action == herdrToggle || request.action == herdrToggleList || request.action == herdrToggleGroup {
		loading.action = "toggle"
	}
	if request.isList() {
		loading.title = herdrOverflowTitle
		if request.group != "" {
			loading.title = herdr.Label(request.group) + " agents"
		}
	} else {
		loading.backScript, err = herdrBackScript(request.host)
	}
	return loading, err
}

func (item *HerdrItem) popupBatches(ctx context.Context, request herdrPopupRequest) (Batches, error) {
	host := request.host
	batches := herdrPopup(host).reset(nil)
	var err error
	if request.isList() {
		batches, err = item.agentPage(ctx, batches, request)
	} else {
		batches, err = item.detailPage(ctx, batches, host, request.address)
	}
	if err != nil {
		return nil, err
	}
	closeTarget := herdrCloseTarget(host, request.address)
	script, err := herdrScript(popupCloseAction, closeTarget)
	if err != nil {
		return nil, err
	}
	batches = herdrPopup(host).control(batches, popupCloseAction, icons.Close, script)
	return herdrPopup(host).open(batches, script), nil
}

func (item *HerdrItem) detailPage(ctx context.Context, batches Batches, host, address string) (Batches, error) {
	terminal, err := item.core.Get(ctx, address)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || !herdrLive(terminal) {
		batches = popupRow(batches, host, "title", "", "Agent details")
		batches = popupRow(batches, host, "header", "", "Agent unavailable — close and reopen to retry")
		return herdrDetailBack(batches, host)
	}
	title, rows := herdrDetails(address, terminal)
	batches = popupRow(batches, host, "title", "", title)
	for index, row := range rows {
		if row[1] != "" {
			batches = popupRow(batches, host, "row."+strconv.Itoa(index), row[0], row[1])
		}
	}
	return herdrDetailBack(batches, host)
}

func herdrDetailBack(batches Batches, host string) (Batches, error) {
	script, err := herdrBackScript(host)
	if err != nil {
		return nil, err
	}
	if script != "" {
		batches = herdrPopup(host).control(batches, popupPreviousControl, icons.Back, script)
	}
	return batches, nil
}

func herdrBackScript(host string) (string, error) {
	if host == herdrOverflow {
		return herdrScript("list", "0")
	}
	if status, grouped := strings.CutPrefix(host, "herdr.group."); grouped {
		return herdrScript(herdrGroupAction, status+":0")
	}
	return "", nil
}

func (item *HerdrItem) agentPage(ctx context.Context, batches Batches, request herdrPopupRequest) (Batches, error) {
	host := request.host
	agents, queryErr := item.core.List(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if queryErr != nil {
		agents = nil
	}
	herdr.Sort(agents)
	title, message := herdrOverflowTitle, "No more agents"
	if request.group == "" {
		agents = layoutHerdrAgents(agents, item.limit).overflow
	} else {
		agents = slices.DeleteFunc(agents, func(agent herdr.Agent) bool { return agent.Status != request.group })
		title = herdr.Label(request.group) + " agents"
		message = "No " + strings.ToLower(title)
	}
	rows := make([]popupEntry, 0, len(agents))
	for _, agent := range agents {
		action, target := "details", agent.Address
		if request.group != "" {
			action, target = herdrGroupDetails, request.group+":"+agent.Address
		}
		script, err := herdrScript(action, target)
		if err != nil {
			return nil, err
		}
		label := agent.Address + " · " + agent.App + " · " + herdr.Label(agent.Status)
		if agent.Where != "" {
			label += " · " + agent.Where
		}
		rows = append(rows, popupEntry{value: label, script: script})
	}
	if len(agents) > 0 {
		message = ""
	}
	if queryErr != nil {
		message = "Core unavailable — refresh to retry"
	}
	rendered, err := herdrPopup(host).page(popupPage{
		title: title, message: message, entries: rows, index: request.page,
		action: func(action string, index int) (string, error) {
			if action == popupCloseAction {
				return herdrScript(popupCloseAction, herdrCloseTarget(host, ""))
			}
			if request.group != "" {
				return herdrScript(herdrGroupAction, request.group+":"+strconv.Itoa(index))
			}
			return herdrScript("list", strconv.Itoa(index))
		},
	})
	if err != nil {
		return nil, err
	}
	return append(batches, rendered...), nil
}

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

const herdrOverflowTitle = "More Herdr agents"

// herdrLive reports whether Core returned details worth showing.
func herdrLive(terminal herdr.Terminal) bool {
	return terminal.State == "live" && terminal.Status != nil
}

func herdrStatusText(status string) string {
	return herdr.Label(status) + " (" + status + ")"
}
