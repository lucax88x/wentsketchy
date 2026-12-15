package items

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// popupOffscreen is where SketchyBar parks its own hidden windows.
const popupOffscreen = "-9999"

// prewarmedPopups lists the popups with fixed hosts. Herdr hosts come and go
// with agents, so their popups are not opened ahead of time.
func prewarmedPopups() []popupView {
	return []popupView{
		themeMenu(), datePopup(), cpuProcessPopup(), wifiDetailsPopup(),
		newPopup(aerospaceHelpName, helpPageSize),
	}
}

// PrewarmPopups opens each fixed popup once, off screen, and closes it again.
// SketchyBar creates an item's native window on its first draw and keeps it
// until the item is removed. That creation is most of a first click's cost,
// so doing it once per bar start keeps later clicks fast.
func PrewarmPopups(ctx context.Context, bar sketchybar.API) error {
	for _, view := range prewarmedPopups() {
		if err := withPopupLock(ctx, func() error { return view.prewarm(ctx, bar) }); err != nil {
			return err
		}
	}
	return nil
}

func (view popupView) prewarm(ctx context.Context, bar sketchybar.API) error {
	state, err := bar.QueryBar(ctx)
	if err != nil || !slices.Contains(state.Items, view.host) {
		return err
	}
	// A popup the user already opened has its windows; leave it alone.
	visible, err := bar.PopupVisible(ctx, view.host)
	if err != nil || visible {
		return err
	}
	var batches Batches
	for _, name := range view.names() {
		if popupControl(name) {
			batches = view.control(batches, name, " ", "")
		} else {
			batches = view.row(batches, name, popupEntry{value: " "})
		}
	}
	batches = append(view.contents(state.Items), view.layout(batches, state.Position)...)
	// Overrides layout's offset, which comes earlier in the same message.
	batches = batch(batches, s("--set", view.host, "popup.y_offset="+popupOffscreen, "popup.drawing=on"))
	openErr := bar.Run(ctx, Flatten(batches...))
	if openErr == nil {
		// The second bounds pass creates the nested body's row windows.
		openErr = bar.Run(ctx, s("--set", view.host, "popup.horizontal=on"))
	}
	closeCtx := ctx
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		closeCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
	}
	closing := batch(view.close(nil), s("--set", view.host, "popup.y_offset=0"))
	return errors.Join(openErr, bar.Run(closeCtx, Flatten(closing...)))
}
