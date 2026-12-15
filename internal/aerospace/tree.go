package aerospace

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"sync"
)

type TreeBuilder interface {
	// Workspace id is ordered because of numbers, but windows cannot be ordered
	Build(ctx context.Context) (*Tree, error)
}

type realTreeBuilder struct {
	logger *slog.Logger
	api    API
}

func NewTreeBuilder(logger *slog.Logger, api API) TreeBuilder {
	return realTreeBuilder{
		logger,
		api,
	}
}

func (t realTreeBuilder) Build(ctx context.Context) (*Tree, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var fullWindows []*FullWindow
	var workers sync.WaitGroup
	workers.Go(func() {
		var err error
		fullWindows, err = t.api.FullWindows(ctx)
		if err != nil {
			cancel(err)
		}
	})
	fullWorkspaces, err := t.api.FullWorkspaces(ctx)
	if err != nil {
		cancel(err)
	}
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}

	return buildTree(fullWorkspaces, fullWindows)
}

func buildTree(fullWorkspaces []*FullWorkspace, fullWindows []*FullWindow) (*Tree, error) {
	indexedMonitors := make(IndexedMonitors, 0)
	indexedWorkspaces := make(IndexedWorkspaces, 0)
	indexedWindows := make(IndexedWindows, 0)

	workspaceMonitors := make(map[WorkspaceID]MonitorID, len(fullWorkspaces))
	for _, fullWorkspace := range fullWorkspaces {
		workspaceMonitors[fullWorkspace.ID] = fullWorkspace.MonitorID
		if fullWorkspace.DisplayID <= 0 {
			return nil, fmt.Errorf("workspace %q has invalid display ID %d", fullWorkspace.ID, fullWorkspace.DisplayID)
		}
		_, foundWorkspace := indexedWorkspaces[fullWorkspace.ID]
		if !foundWorkspace {
			indexedWorkspaces[fullWorkspace.ID] = &WorkspaceWithWindowIDs{
				fullWorkspace.ID,
				make([]WindowID, 0),
			}
		}

		monitor, foundMonitor := indexedMonitors[fullWorkspace.MonitorID]
		if !foundMonitor {
			monitor = &MonitorWithWorkspaceIDs{
				Monitor: fullWorkspace.MonitorID, DisplayID: fullWorkspace.DisplayID,
				Workspaces: make([]WorkspaceID, 0),
			}

			indexedMonitors[fullWorkspace.MonitorID] = monitor
		}
		if monitor.DisplayID != fullWorkspace.DisplayID {
			return nil, fmt.Errorf("monitor %d changed display ID during workspace query", monitor.Monitor)
		}

		if !containsString(monitor.Workspaces, fullWorkspace.ID) {
			monitor.Workspaces = append(monitor.Workspaces, fullWorkspace.ID)
		}
	}

	for _, fullWindow := range fullWindows {
		indexedWindows[fullWindow.ID] = &Window{
			ID:  fullWindow.ID,
			App: fullWindow.App,
		}

		workspace, foundWorkspace := indexedWorkspaces[fullWindow.WorkspaceID]
		if !foundWorkspace || workspaceMonitors[fullWindow.WorkspaceID] != fullWindow.MonitorID {
			return nil, fmt.Errorf("workspace %q changed during window query", fullWindow.WorkspaceID)
		}

		workspace.Windows = append(workspace.Windows, fullWindow.ID)
	}

	sortWorkspaces(indexedMonitors)

	branches := make([]*Branch, 0)
	for _, monitor := range indexedMonitors {
		branchWorkspaces := make([]*WorkspaceWithWindowIDs, 0)

		for _, workspaceID := range monitor.Workspaces {
			workspace := indexedWorkspaces[workspaceID]

			branchWorkspaces = append(branchWorkspaces, &WorkspaceWithWindowIDs{
				Workspace: workspaceID,
				Windows:   workspace.Windows,
			})
		}

		branch := &Branch{
			Monitor:    monitor.Monitor,
			DisplayID:  monitor.DisplayID,
			Workspaces: branchWorkspaces,
		}

		branches = append(branches, branch)
	}
	sort.Slice(branches, func(i, j int) bool { return branches[i].Monitor < branches[j].Monitor })

	return &Tree{
		branches,
		indexedMonitors,
		indexedWorkspaces,
		indexedWindows,
	}, nil
}

func containsString(slice []string, e string) bool {
	for _, a := range slice {
		if a == e {
			return true
		}
	}
	return false
}

func indexWindows(windows []*Window) IndexedWindows {
	indexedWindows := make(IndexedWindows, len(windows))

	for _, window := range windows {
		indexedWindows[window.ID] = window
	}

	return indexedWindows
}

func indexFullWindows(windows []*FullWindow) IndexedFullWindows {
	indexedFullWindows := make(IndexedFullWindows, len(windows))

	for _, window := range windows {
		indexedFullWindows[window.ID] = window
	}

	return indexedFullWindows
}

func sortWorkspaces(indexedMonitors IndexedMonitors) {
	for _, monitor := range indexedMonitors {
		sort.Slice(monitor.Workspaces, func(i, j int) bool {
			left, _ := strconv.Atoi(monitor.Workspaces[i])
			right, _ := strconv.Atoi(monitor.Workspaces[j])

			return left < right
		})
	}
}

type IndexedMonitors = map[int]*MonitorWithWorkspaceIDs
type IndexedWorkspaces = map[string]*WorkspaceWithWindowIDs
type IndexedWindows = map[int]*Window
type IndexedFullWindows = map[int]*FullWindow

type Tree struct {
	Monitors []*Branch

	IndexedMonitors   IndexedMonitors
	IndexedWorkspaces IndexedWorkspaces
	IndexedWindows    IndexedWindows
}

type Branch struct {
	Monitor    MonitorID
	DisplayID  int
	Workspaces []*WorkspaceWithWindowIDs
}

type MonitorWithWorkspaceIDs struct {
	Monitor    MonitorID
	DisplayID  int
	Workspaces []WorkspaceID
}

type WorkspaceWithWindowIDs struct {
	Workspace WorkspaceID
	Windows   []WindowID
}
