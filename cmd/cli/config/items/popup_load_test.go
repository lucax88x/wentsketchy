//nolint:testpackage // Verify loading generations and close/commit races under the real callback lock.
package items

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func loadTestPage(view popupView, title string) (Batches, error) {
	return view.page(popupPage{title: title, entries: []popupEntry{{value: title}},
		action: func(string, int) (string, error) { return "true", nil },
	})
}

func waitPopupLoad(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("popup callback did not finish promptly")
		return nil
	}
}

func TestUnitPopupLoadSkeletonAndImmediateClose(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	view := newPopup("loading.close", 3)
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	request := popupLoadRequest{action: "toggle", title: "Processes", closeScript: "true # " + t.Name()}
	// The first lock release follows the loading frame of a collection slower than the grace period.
	shown, release, result := make(chan struct{}, 1), make(chan struct{}), make(chan error, 1)
	lock := func(ctx context.Context, action func() error) error {
		err := withPopupLock(ctx, action)
		select {
		case shown <- struct{}{}:
		default:
		}
		return err
	}
	go func() {
		result <- view.load(ctx, bar, lock, request, func(ctx context.Context) (Batches, error) {
			select {
			case <-release:
				return loadTestPage(view, "late data")
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	}()
	select {
	case <-shown:
	case <-time.After(2 * time.Second):
		t.Fatal("loading frame was not shown")
	}
	require.Equal(t, "Loading…", bar.props[view.host+".header"]["label"])
	require.Equal(t, "on", bar.props[view.host]["popup.drawing"])
	require.Contains(t, bar.props[view.host+".row.0"]["label"], "━")
	require.Empty(t, bar.props[view.host+".row.0"]["click_script"])
	require.Equal(t, "off", bar.props[view.host+".refresh"]["drawing"])
	require.Equal(t, request.closeScript, bar.props[view.host+".close"]["click_script"])
	closeCtx, stopClose := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer stopClose()
	request.action = popupCloseAction
	require.NoError(t, view.load(closeCtx, bar, withPopupLock, request, func(context.Context) (Batches, error) {
		t.Error("close must not collect data")
		return nil, nil
	}))
	require.Equal(t, "off", bar.props[view.host]["popup.drawing"])
	close(release)
	require.NoError(t, waitPopupLoad(t, result))
	require.Equal(t, "off", bar.props[view.host]["popup.drawing"], "late data must not reopen a closed popup")
	require.NotContains(t, bar.props[view.host+".title"]["label"], "late data")
	token, err := bar.PopupToken(t.Context(), view.host)
	require.NoError(t, err)
	require.Empty(t, token)
}

func TestUnitPopupLoadNewerRequestWins(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	view := newPopup("loading.latest", 2)
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	request := popupLoadRequest{action: popupPageAction, title: "Example", closeScript: "true # " + t.Name()}
	started, release, result := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		result <- view.load(ctx, bar, withPopupLock, request, func(ctx context.Context) (Batches, error) {
			close(started)
			select {
			case <-release:
				return loadTestPage(view, "old page")
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("collection did not start")
	}
	newCtx, stopNew := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer stopNew()
	require.NoError(t, view.load(newCtx, bar, withPopupLock, request, func(context.Context) (Batches, error) {
		return loadTestPage(view, "new page")
	}))
	close(release)
	require.NoError(t, waitPopupLoad(t, result))
	require.Contains(t, bar.props[view.host+".title"]["label"], "new page")
	require.Equal(t, "new page", bar.props[view.host+".row.0"]["label"])
	require.NotContains(t, bar.props[view.host+".row.0"]["label"], "━")
}

func TestUnitPopupLoadCancellationAndFailure(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(map[bool]string{false: "failure", true: "cancelled"}[cancelled], func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			view := newPopup("loading.failure", 2)
			bar := &processPopupBar{props: make(map[string]map[string]string)}
			request := popupLoadRequest{title: "Example", closeScript: "true # " + t.Name()}
			failure := errors.New("callback failed")
			err := view.load(ctx, bar, withPopupLock, request, func(context.Context) (Batches, error) {
				if cancelled {
					cancel()
					return nil, ctx.Err()
				}
				return nil, failure
			})
			if cancelled {
				require.ErrorIs(t, err, context.Canceled)
			} else {
				require.ErrorIs(t, err, failure)
			}
			require.Equal(t, "off", bar.props[view.host]["popup.drawing"])
			token, err := bar.PopupToken(t.Context(), view.host)
			require.NoError(t, err)
			require.Empty(t, token)
		})
	}
}

type recordingPopupBar struct {
	*processPopupBar
	runs []string
}

func (bar *recordingPopupBar) Run(ctx context.Context, argv []string) error {
	bar.runs = append(bar.runs, strings.Join(argv, " "))
	return bar.processPopupBar.Run(ctx, argv)
}

func TestUnitPopupLoadFastCollectionSkipsSkeleton(t *testing.T) {
	view := newPopup("loading.fast", 2)
	bar := &recordingPopupBar{processPopupBar: &processPopupBar{props: make(map[string]map[string]string)}}
	request := popupLoadRequest{action: "toggle", title: "Example", closeScript: "true # " + t.Name()}
	require.NoError(t, view.load(t.Context(), bar, withPopupLock, request, func(context.Context) (Batches, error) {
		return loadTestPage(view, "quick data")
	}))
	require.Equal(t, "on", bar.props[view.host]["popup.drawing"])
	require.Equal(t, "quick data", bar.props[view.host+".row.0"]["label"])
	for _, run := range bar.runs {
		require.NotContains(t, run, "Loading…")
	}
	token, err := bar.PopupToken(t.Context(), view.host)
	require.NoError(t, err)
	require.Empty(t, token)
}
