package items

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const herdrDoneStatus = "done"
const herdrErrorStatus = "error"
const herdrIdleStatus = "idle"

type herdrBarEntry struct {
	name, address, status string
	count                 int
}

type herdrLayout struct {
	entries  []herdrBarEntry
	overflow []herdr.Agent
}

func herdrGroupStatuses() []string {
	return []string{herdrDoneStatus, herdrErrorStatus, herdrIdleStatus}
}

func herdrGrouped(status string) bool {
	return status == herdrIdleStatus || status == herdrDoneStatus || status == herdrErrorStatus
}

func herdrGroupName(status string) string { return "herdr.group." + status }

func herdrDisplayRank(status string) int {
	switch status {
	case "working":
		return 0
	case "blocked":
		return 1
	case herdrDoneStatus:
		return 3
	case herdrErrorStatus:
		return 4
	case herdrIdleStatus:
		return 5
	default:
		return 2
	}
}

// Counted groups never consume the individual-agent limit.
func layoutHerdrAgents(agents []herdr.Agent, limit int) herdrLayout {
	agents = slices.Clone(agents)
	slices.SortFunc(agents, func(a, b herdr.Agent) int {
		if difference := herdrDisplayRank(a.Status) - herdrDisplayRank(b.Status); difference != 0 {
			return difference
		}
		return cmp.Compare(a.Address, b.Address)
	})
	counts := make(map[string]int)
	for _, agent := range agents {
		if herdrGrouped(agent.Status) {
			counts[agent.Status]++
		}
	}
	var layout herdrLayout
	seen := make(map[string]bool)
	individuals := 0
	for _, agent := range agents {
		switch {
		case herdrGrouped(agent.Status):
			if !seen[agent.Status] {
				layout.entries = append(layout.entries, herdrBarEntry{
					name: herdrGroupName(agent.Status), status: agent.Status, count: counts[agent.Status],
				})
				seen[agent.Status] = true
			}
		case individuals < limit:
			layout.entries = append(layout.entries, herdrBarEntry{
				name: herdrName(agent.Address), address: agent.Address, status: agent.Status,
			})
			individuals++
		default:
			layout.overflow = append(layout.overflow, agent)
		}
	}
	return layout
}

func orderHerdrEntries(batches Batches, entries []herdrBarEntry, position sketchybar.Position, existing []string) Batches {
	names := make([]string, 0, 2*(len(entries)+1))
	for _, entry := range entries {
		names = append(names, entry.name, entry.name+".spacer")
	}
	names = append(names, herdrOverflow, herdrOverflow+".spacer")
	// SketchyBar lays out right and left_notch items from right to left.
	if rightToLeft(position) {
		slices.Reverse(names)
	}
	anchor := slices.Index(existing, herdrAnchor)
	if anchor >= len(names) && slices.Equal(existing[anchor-len(names):anchor], names) {
		return batches
	}
	for _, name := range names {
		batches = batch(batches, s("--move", name, "before", herdrAnchor))
	}
	return batches
}

func animateHerdrWidth(batches Batches, name string, width int) Batches {
	return batch(batches, s("--animate", "tanh", settings.Sketchybar.Aerospace.TransitionTime,
		"--set", name, "width="+strconv.Itoa(width)))
}

func (entry herdrBarEntry) width() int {
	if entry.name == "" {
		return 0
	}
	if entry.count == 0 {
		return 28
	}
	return 34 + 8*len(strconv.Itoa(entry.count))
}

func renderHerdrEntry(batches Batches, entry, previous herdrBarEntry) Batches {
	label, labelDrawing := "", drawingOff
	if entry.count > 0 {
		label, labelDrawing = strconv.Itoa(entry.count), "on"
	}
	batches = batch(batches, s("--set", entry.name, "drawing=on", "icon="+herdrBot, "icon.drawing=on",
		"icon.color="+herdrColor(entry.status), "background.drawing=on",
		"label="+label, "label.drawing="+labelDrawing,
		"label.font="+settings.Sketchybar.LabelFont+":Semibold:11.0"))
	batches = batch(batches, s("--set", entry.name+".spacer", "drawing=on"))
	if previous.width() != entry.width() {
		return animateHerdrWidth(batches, entry.name, entry.width())
	}
	return batches
}

func collapseHerdrGroups(batches Batches, wanted map[string]herdrBarEntry, previous *herdrRenderState) Batches {
	for _, status := range herdrGroupStatuses() {
		name := herdrGroupName(status)
		if wanted[name].name != "" || (previous != nil && previous.entries[name].name == "") {
			continue
		}
		batches = herdrPopup(name).close(batches)
		batches = batch(batches, s("--set", name, "icon.drawing=off", "label.drawing=off", "label=",
			"background.drawing=off", "padding_right=0", "--set", name+".spacer", "drawing=off"))
		batches = animateHerdrWidth(batches, name, 0)
	}
	return batches
}
