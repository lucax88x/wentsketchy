package items

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const popupPageSize = 15
const popupPageAction = "page"
const popupCloseAction = "close"
const popupPreviousControl = "previous"
const popupNextControl = "next"
const popupRefreshControl = "refresh"

// statusLabel heads status rows in detail popups.
const statusLabel = "Status"

// popupView owns presentation only. Widgets supply rows and trusted callback scripts.
type popupView struct {
	host                 string
	rows                 int
	keyWidth, valueWidth int
	align, keyFont       string
}

type popupEntry struct {
	key, value, script string
}

type popupPage struct {
	title, message string
	header         popupEntry
	entries        []popupEntry
	index          int
	action         func(action string, page int) (string, error)
}

func newPopup(host string, rows int) popupView {
	return popupView{host: host, rows: max(1, rows), keyWidth: 180, valueWidth: 440, align: "left"}
}

func (view popupView) names() []string {
	names := []string{"title", "header"}
	for index := range view.rows {
		names = append(names, "row."+strconv.Itoa(index))
	}
	return append(names, popupPreviousControl, popupNextControl, popupRefreshControl, popupCloseAction)
}

func (view popupView) init(batches Batches) Batches {
	parent := "popup"
	frame := withFrameGeometry(sketchybar.BackgroundOptions{
		Drawing: "on",
		Color:   sketchybar.ColorOptions{Color: metricTint(metricSurface(), "ff")},
		Border:  sketchybar.BorderOptions{Color: metricTint(settings.Sketchybar.ItemBorderColor, "40")},
	})
	batches = batch(batches, m(s("--set", view.host,
		"popup.drawing=off", "popup.align="+view.align, "popup.height=24",
		"popup.horizontal=on"), frame.ToArgs(&parent)))
	batches = view.initBody(batches)
	batches = batch(batches, s("--add", "item", view.host+".dismiss", "popup."+view.host,
		"--set", view.host+".dismiss", "drawing=off", "updates=off", "update_freq=0", "script=", "click_script=",
		"--subscribe", view.host+".dismiss", "mouse.exited.global"))
	return batches
}

func (view popupView) initBody(batches Batches) Batches {
	return batch(batches, s("--add", "item", view.host+".body", "popup."+view.host,
		"--set", view.host+".body", "drawing=off", "width=1", "padding_left=0", "padding_right=0",
		"icon.drawing=off", "label.drawing=off", "background.drawing=on", "background.color=0x00000000",
		"background.border_width=0", "background.height=24", "background.y_offset=0", "updates=off", "script=", "click_script=",
		"popup.drawing=off", "popup.horizontal=off", "popup.align=left", "popup.height=24",
		"popup.background.drawing=on", "popup.background.color=0x00000000",
		"popup.background.border_width=0", "popup.background.corner_radius=0"))
}

func popupControl(name string) bool {
	return name == popupPreviousControl || name == popupNextControl || name == popupRefreshControl || name == popupCloseAction
}

// contents creates rows on first use. Inventory, rather than process-local state,
// makes subsequent callback processes reuse them and repairs partial creation.
func (view popupView) contents(existing []string) Batches {
	var batches Batches
	if !slices.Contains(existing, view.host+".body") {
		batches = view.initBody(batches)
	}
	for _, name := range view.names() {
		if name == popupPreviousControl {
			// Keep content earlier in the global inventory than footer spacers,
			// so content rows receive clicks in the overlapping native windows.
			batches = view.footerSpacer(batches, existing, "footer.left")
		}
		if slices.Contains(existing, view.host+"."+name) {
			continue
		}
		parent := view.host + ".body"
		if popupControl(name) {
			parent = view.host
		}
		batches = batch(batches, s("--add", "item", view.host+"."+name, "popup."+parent,
			"--set", view.host+"."+name, "drawing=off", "updates=off", "script=", "click_script="))
	}
	return view.footerSpacer(batches, existing, "footer.right")
}

func (view popupView) footerSpacer(batches Batches, existing []string, name string) Batches {
	if slices.Contains(existing, view.host+"."+name) {
		return batches
	}
	return batch(batches, s("--add", "item", view.host+"."+name, "popup."+view.host,
		"--set", view.host+"."+name, "drawing=off", "width=0", "padding_left=0", "padding_right=0",
		"icon.drawing=off", "label.drawing=off", "background.drawing=off", "updates=off", "script=", "click_script="))
}

// One outer frame contains a transparent vertical body and horizontal controls.
// The body covers the upper portion of the footer's native windows, leaving one
// 24-point action row at the bottom without a second frame or border seam.
func (view popupView) layout(batches Batches, position string) Batches {
	visible := make(map[string]bool)
	for _, properties := range batches {
		if len(properties) < 3 || properties[0] != "--set" {
			continue
		}
		for _, property := range properties[2:] {
			if property == "drawing=on" || property == "drawing=off" {
				visible[properties[1]] = property == "drawing=on"
			}
		}
	}
	rows, controls := 0, 0
	for _, name := range view.names() {
		if !visible[view.host+"."+name] {
			continue
		}
		if popupControl(name) {
			controls++
		} else {
			rows++
		}
	}
	bodyHeight := rows * 24
	height := bodyHeight + 24
	bodyOffset := -height
	if position == "bottom" {
		bodyOffset = bodyHeight
	}
	// Fixed text widths already include text padding in SketchyBar.
	space := max(0, view.keyWidth+view.valueWidth-1-controls*32)
	batches = batch(batches, s("--set", view.host, "popup.y_offset=0",
		"--set", view.host+".body", "drawing=on", "background.height="+strconv.Itoa(height),
		"popup.drawing=on", "popup.y_offset="+strconv.Itoa(bodyOffset)))
	batches = batch(batches, s("--set", view.host+".footer.left", "drawing=on", "width="+strconv.Itoa(space/2),
		"--set", view.host+".footer.right", "drawing=on", "width="+strconv.Itoa(space-space/2)))
	for _, name := range []string{popupPreviousControl, popupNextControl, popupRefreshControl, popupCloseAction} {
		batches = batch(batches, s("--set", view.host+"."+name, "y_offset="+strconv.Itoa(-bodyHeight/2)))
	}
	return batches
}

func (view popupView) apply(ctx context.Context, bar sketchybar.API, batches Batches) error {
	state, err := bar.QueryBar(ctx)
	if err != nil {
		return err
	}
	prepared := view.contents(state.Items)
	return view.present(ctx, bar, append(prepared, view.layout(batches, state.Position)...))
}

func (view popupView) present(ctx context.Context, bar sketchybar.API, batches Batches) error {
	if err := bar.Run(ctx, Flatten(batches...)); err != nil {
		return err
	}
	// Nested popups need a second bounds pass after the footer's windows move.
	// Setting layout directly avoids forced updates and widget data collection.
	if err := bar.Run(ctx, s("--set", view.host, "popup.horizontal=on")); err != nil {
		return err
	}
	view.notifyPointer(ctx, bar)
	return nil
}

func (view popupView) reset(batches Batches) Batches {
	for _, name := range view.names() {
		batches = view.hide(batches, name)
	}
	return batches
}

func (view popupView) hide(batches Batches, name string) Batches {
	return batch(batches, m(view.rowArgs(name, popupEntry{}), s("drawing=off")))
}

func (view popupView) row(batches Batches, name string, entry popupEntry) Batches {
	return batch(batches, view.rowArgs(name, entry))
}

// Every render restores the entire row style, including after a control or message.
func (view popupView) rowArgs(name string, entry popupEntry) []string {
	iconDrawing, labelWidth, leftPadding := "on", view.valueWidth, 0
	if entry.key == "" {
		iconDrawing, labelWidth, leftPadding = drawingOff, view.keyWidth+view.valueWidth, 14
	}
	keyFont := view.keyFont
	if keyFont == "" {
		keyFont = settings.Sketchybar.LabelFont + ":Regular:12.0"
	}
	labelFont, labelColor := settings.Sketchybar.LabelFont+":Regular:12.0", settings.Sketchybar.LabelColor
	keyColor := metricTint(labelColor, "cc")
	if view.keyFont != "" {
		keyColor = labelColor
	}
	switch name {
	case "title":
		labelFont = settings.Sketchybar.LabelFont + ":Semibold:14.0"
	case "header":
		labelFont = settings.Sketchybar.LabelFont + ":Medium:11.0"
		labelColor = metricTint(labelColor, "cc")
		keyColor = labelColor
		if view.keyFont == "" {
			keyFont = labelFont
		}
	}
	// Native color changes enable the background, so restore drawing last.
	return s("--set", view.host+"."+name, "drawing=on", "padding_left=0", "padding_right=0", "y_offset=0",
		"background.drawing=off", "background.color="+metricTint(settings.Sketchybar.LabelColor, "08"),
		"background.border_width=0", "background.height=22", "background.y_offset=0", "background.corner_radius=4",
		"icon.drawing="+iconDrawing, "icon="+cleanPopupText(entry.key), "label="+cleanPopupText(entry.value),
		"icon.width="+strconv.Itoa(view.keyWidth), "icon.align=left", "icon.font="+keyFont,
		"icon.padding_left=14", "icon.padding_right=0", "icon.y_offset=0", "icon.color="+keyColor,
		"label.drawing=on", "label.align=left", "label.font="+labelFont, "label.color="+labelColor,
		"label.width="+strconv.Itoa(labelWidth), "label.padding_left="+strconv.Itoa(leftPadding),
		"label.padding_right=14", "label.y_offset=0", "label.max_chars=64", "scroll_texts=on",
		"click_script="+entry.script, "background.drawing=off")
}

func (view popupView) control(batches Batches, name, icon, script string) Batches {
	properties := view.rowArgs(name, popupEntry{script: script})
	properties = append(properties, "background.drawing=on", "icon.drawing=on", "icon="+icon,
		"icon.font="+settings.Sketchybar.IconFont+":Regular:14.0", "icon.color="+settings.Sketchybar.LabelColor,
		"icon.width=32", "icon.align=center", "icon.padding_left=0", "icon.padding_right=0",
		"label.drawing=off", "label.width=0", "label.padding_left=0", "label.padding_right=0", "scroll_texts=off")
	return batch(batches, properties)
}

func (view popupView) page(page popupPage) (Batches, error) {
	pages := max(1, (len(page.entries)+view.rows-1)/view.rows)
	index := min(max(page.index, 0), pages-1)
	title := fmt.Sprintf("%s — %d/%d", page.title, index+1, pages)
	if page.message != "" {
		title = page.title
	}
	batches := view.row(nil, "title", popupEntry{value: title})
	switch {
	case page.message != "":
		batches = view.row(batches, "header", popupEntry{value: page.message})
	case page.header.key != "" || page.header.value != "":
		batches = view.row(batches, "header", page.header)
	default:
		batches = view.hide(batches, "header")
	}
	for offset := range view.rows {
		name := "row." + strconv.Itoa(offset)
		at := index*view.rows + offset
		switch {
		case page.message == "" && at < len(page.entries):
			batches = view.row(batches, name, page.entries[at])
		case page.message == "" && pages > 1:
			// Blank rows keep every page the same height, so the paging
			// controls stay under the pointer that clicked them.
			batches = view.row(batches, name, popupEntry{})
		default:
			batches = view.hide(batches, name)
		}
	}
	var closeScript string
	for _, control := range []struct {
		name, icon, action string
		index              int
		visible            bool
	}{
		{popupPreviousControl, icons.Previous, popupPageAction, index - 1, page.message == "" && index > 0},
		{popupNextControl, icons.Next, popupPageAction, index + 1, page.message == "" && index+1 < pages},
		{popupRefreshControl, icons.Refresh, popupPageAction, index, true},
		{popupCloseAction, icons.Close, popupCloseAction, 0, true},
	} {
		if !control.visible {
			batches = view.hide(batches, control.name)
			continue
		}
		script, err := page.action(control.action, control.index)
		if err != nil {
			return nil, err
		}
		if control.action == popupCloseAction {
			closeScript = script
		}
		batches = view.control(batches, control.name, control.icon, script)
	}
	return view.open(batches, closeScript), nil
}

func (view popupView) open(batches Batches, closeScript string) Batches {
	// Forced updates and unrelated events must not invoke the Close callback.
	script := `if [ "$SENDER" = "mouse.exited.global" ]; then ` + closeScript + `; fi`
	return batch(batches, s("--set", view.host, "popup.drawing=on",
		"--set", view.host+".dismiss", "updates=on", "script="+script))
}

func (view popupView) close(batches Batches) Batches {
	return batch(batches, s("--set", view.host, "popup.drawing=off",
		"--set", view.host+".body", "drawing=off", "popup.drawing=off", "script=",
		"--set", view.host+".dismiss", "updates=off", "script="))
}

func cleanPopupText(value string) string {
	return strings.Join(strings.FieldsFunc(value, func(r rune) bool { return r < 32 || r == 127 }), " ")
}
