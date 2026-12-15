package items

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
)

type popupLocker func(context.Context, func() error) error

type popupLoadRequest struct {
	action, title, closeScript, backScript string
	requireHost                            bool
	prepare                                func(Batches, []string) Batches
	inventory                              func(context.Context) (query.Bar, error)
}

// popupLoadGrace is how long a click waits for data before showing the loading
// frame. Fast collections then render once, without a flash of placeholders.
const popupLoadGrace = 100 * time.Millisecond

type popupLoadResult struct {
	batches Batches
	err     error
}

// load waits under the callback lock only for the short grace period. A slower
// collection continues after the loading frame is visible, so a separate
// callback can close or supersede it.
func (view popupView) load(
	ctx context.Context, bar sketchybar.API, lock popupLocker, request popupLoadRequest,
	collect func(context.Context) (Batches, error),
) error {
	token, started := rand.Text(), false
	inventory := bar.QueryBar
	if request.inventory != nil {
		inventory = request.inventory
	}
	var results chan popupLoadResult
	err := lock(ctx, func() error {
		state, err := inventory(ctx)
		if err != nil || request.requireHost && !slices.Contains(state.Items, view.host) {
			return err
		}
		closed, err := view.closeRequest(ctx, bar, request.action)
		if err != nil || closed {
			return err
		}
		results = make(chan popupLoadResult, 1)
		go func() {
			batches, err := collect(ctx)
			results <- popupLoadResult{batches, err}
		}()
		grace := time.NewTimer(popupLoadGrace)
		defer grace.Stop()
		select {
		case result := <-results:
			results = nil
			return view.commitLoad(ctx, bar, state, request, result)
		case <-grace.C:
		}
		batches := view.loading(request)
		batches = append(view.contents(state.Items), batches...)
		batches = view.layout(batches, state.Position)
		if request.prepare != nil {
			batches = request.prepare(batches, state.Items)
		}
		// This item never polls. Its harmless no-op script stores the generation
		// in SketchyBar, shared by fresh callback processes and scoped to this bar.
		batches = batch(batches, s("--set", view.host+".body", "script=: "+token))
		if err := view.present(ctx, bar, batches); err != nil {
			return err
		}
		started = true
		return nil
	})
	if err != nil || !started {
		return err
	}
	var result popupLoadResult
	select {
	case result = <-results:
	case <-ctx.Done():
		// A collector that ignores cancellation must not keep the callback alive.
		result.err = ctx.Err()
	}
	return view.finishLoad(ctx, bar, lock, token, result.batches, result.err)
}

// commitLoad renders data that arrived within the grace period. Clearing the
// generation makes any older pending load discard its late result.
func (view popupView) commitLoad(
	ctx context.Context, bar sketchybar.API, state query.Bar, request popupLoadRequest, result popupLoadResult,
) error {
	if ctx.Err() != nil || result.err != nil {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		return errors.Join(cmp.Or(ctx.Err(), result.err), bar.Run(closeCtx, Flatten(view.close(nil)...)))
	}
	batches := batch(result.batches, s("--set", view.host+".body", "script="))
	batches = append(view.contents(state.Items), view.layout(batches, state.Position)...)
	if request.prepare != nil {
		batches = request.prepare(batches, state.Items)
	}
	return view.present(ctx, bar, batches)
}

func (view popupView) closeRequest(ctx context.Context, bar sketchybar.API, action string) (bool, error) {
	closePopup := action == popupCloseAction
	if action == "toggle" {
		visible, err := bar.PopupVisible(ctx, view.host)
		if err != nil {
			return false, err
		}
		closePopup = visible
	}
	if !closePopup {
		return false, nil
	}
	return true, bar.Run(ctx, Flatten(view.close(nil)...))
}

func (view popupView) finishLoad(
	ctx context.Context, bar sketchybar.API, lock popupLocker, token string, batches Batches, collectErr error,
) error {
	finishCtx := ctx
	if ctx.Err() != nil {
		// Reap the loading view even if the collection callback was cancelled.
		var cancel context.CancelFunc
		finishCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		collectErr = ctx.Err()
	}
	return lock(finishCtx, func() error {
		state, err := bar.QueryBar(finishCtx)
		if err != nil || !slices.Contains(state.Items, view.host+".body") {
			return err
		}
		current, err := bar.PopupToken(finishCtx, view.host)
		if err != nil || current != token {
			return err
		}
		visible, err := bar.PopupVisible(finishCtx, view.host)
		if err != nil || !visible {
			return err
		}
		if collectErr != nil {
			return errors.Join(collectErr, bar.Run(finishCtx, Flatten(view.close(nil)...)))
		}
		batches = batch(batches, s("--set", view.host+".body", "script="))
		batches = append(view.contents(state.Items), view.layout(batches, state.Position)...)
		return view.present(finishCtx, bar, batches)
	})
}

func (view popupView) loading(request popupLoadRequest) Batches {
	batches := view.row(nil, "title", popupEntry{value: request.title})
	batches = view.row(batches, "header", popupEntry{value: "Loading…"})
	for index := range view.rows {
		name := "row." + strconv.Itoa(index)
		batches = view.row(batches, name, popupEntry{value: strings.Repeat("━", 24-4*(index%3))})
		batches = batch(batches, s("--set", view.host+"."+name,
			"label.color="+metricTint(settings.Sketchybar.LabelColor, "22"), "scroll_texts=off"))
	}
	for _, name := range []string{popupPreviousControl, popupNextControl, popupRefreshControl} {
		batches = view.hide(batches, name)
	}
	if request.backScript != "" {
		batches = view.control(batches, popupPreviousControl, icons.Back, request.backScript)
	}
	batches = view.control(batches, popupCloseAction, icons.Close, request.closeScript)
	return view.open(batches, request.closeScript)
}
