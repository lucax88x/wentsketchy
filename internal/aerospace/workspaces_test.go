package aerospace_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitWorkspaceDisplayQuery(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$*" = 'list-workspaces --monitor all --format %{workspace}¬%{monitor-id}¬%{monitor-appkit-nsscreen-screens-id}' ] || exit 1
printf '%s' "$WORKSPACE_TEST_OUTPUT"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	logger := testutils.CreateTestLogger()
	api := aerospace.NewAPI(logger, command.NewCommand(logger))
	t.Setenv("WORKSPACE_TEST_OUTPUT", "1¬1¬2\n2¬2¬1\n")
	workspaces, err := api.FullWorkspaces(t.Context())
	require.NoError(t, err)
	require.Equal(t, []*aerospace.FullWorkspace{
		{ID: "1", MonitorID: 1, DisplayID: 2},
		{ID: "2", MonitorID: 2, DisplayID: 1},
	}, workspaces)
	for _, output := range []string{"1¬1\n", "1¬1¬\n", "1¬1¬0\n", "1¬1¬-1\n", "1¬1¬invalid\n"} {
		t.Run(output, func(t *testing.T) {
			t.Setenv("WORKSPACE_TEST_OUTPUT", output)
			_, err := api.FullWorkspaces(t.Context())
			require.Error(t, err)
		})
	}
}

type workspaceAPI struct {
	aerospace.API
	workspaces []*aerospace.FullWorkspace
}

func (api *workspaceAPI) FullWorkspaces(context.Context) ([]*aerospace.FullWorkspace, error) {
	return api.workspaces, nil
}

func (*workspaceAPI) FullWindows(context.Context) ([]*aerospace.FullWindow, error) {
	return nil, nil
}

func TestUnitWorkspaceDisplayTree(t *testing.T) {
	logger := testutils.CreateTestLogger()
	api := &workspaceAPI{workspaces: []*aerospace.FullWorkspace{
		{ID: "9", MonitorID: 1, DisplayID: 2},
		{ID: "10", MonitorID: 2, DisplayID: 1},
		{ID: "1", MonitorID: 1, DisplayID: 2},
		{ID: "2", MonitorID: 2, DisplayID: 1},
	}}
	builder := aerospace.NewTreeBuilder(logger, api)
	data := aerospace.New(logger, api, builder)
	require.NoError(t, data.RefreshTree(t.Context()))
	tree := data.GetTree()
	require.Equal(t, []*aerospace.Branch{
		{Monitor: 1, DisplayID: 2, Workspaces: []*aerospace.WorkspaceWithWindowIDs{
			{Workspace: "1", Windows: []int{}}, {Workspace: "9", Windows: []int{}},
		}},
		{Monitor: 2, DisplayID: 1, Workspaces: []*aerospace.WorkspaceWithWindowIDs{
			{Workspace: "2", Windows: []int{}}, {Workspace: "10", Windows: []int{}},
		}},
	}, tree.Monitors)
	require.Equal(t, 2, tree.IndexedMonitors[1].DisplayID)
	require.Equal(t, 1, tree.IndexedMonitors[2].DisplayID)
	// A transient invalid or inconsistent mapping must not replace the valid tree.
	for _, display := range []int{0, -1, 3} {
		api.workspaces[2].DisplayID = display
		require.Error(t, data.RefreshTree(t.Context()))
		require.Same(t, tree, data.GetTree())
	}
	api.workspaces[2].DisplayID = 2
	api.workspaces[0].DisplayID = 1
	api.workspaces[2].DisplayID = 1
	require.NoError(t, data.RefreshTree(t.Context()))
	require.Equal(t, 1, data.GetTree().Monitors[0].DisplayID)
}

type timedTreeAPI struct {
	aerospace.API
	failWindows bool
	monitor     int
}

func (*timedTreeAPI) FullWorkspaces(ctx context.Context) ([]*aerospace.FullWorkspace, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(20 * time.Millisecond):
		return []*aerospace.FullWorkspace{{ID: "one", MonitorID: 1, DisplayID: 1}}, nil
	}
}
func (api *timedTreeAPI) FullWindows(ctx context.Context) ([]*aerospace.FullWindow, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(10 * time.Millisecond):
		if api.failWindows {
			return nil, errors.New("window query failed")
		}
		return []*aerospace.FullWindow{{ID: 1, WorkspaceID: "one", MonitorID: api.monitor}}, nil
	}
}

func TestUnitTreeQueriesOverlapAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := &timedTreeAPI{monitor: 1}
		logger := testutils.CreateTestLogger()
		data := aerospace.New(logger, api, aerospace.NewTreeBuilder(logger, api))
		start := time.Now()
		require.NoError(t, data.RefreshTree(t.Context()))
		require.Equal(t, 20*time.Millisecond, time.Since(start))
		tree := data.GetTree()
		api.failWindows = true
		start = time.Now()
		require.ErrorContains(t, data.RefreshTree(t.Context()), "window query failed")
		require.Equal(t, 10*time.Millisecond, time.Since(start), "the sibling query must stop on error")
		require.Same(t, tree, data.GetTree())
		api.failWindows, api.monitor = false, 2
		require.ErrorContains(t, data.RefreshTree(t.Context()), "changed during window query")
		require.Same(t, tree, data.GetTree())
	})
}
