//nolint:testpackage // Verify shared paging, safe row text, and action reset across consumers.
package items

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/stretchr/testify/require"
)

func TestUnitPopupContentsAreLazyAndReused(t *testing.T) {
	view := newPopup("example", 2)
	initial := Flatten(view.init(nil)...)
	for _, name := range view.names() {
		require.NotContains(t, initial, "example."+name)
	}
	bar := &processPopupBar{props: map[string]map[string]string{"example": {}, "example.dismiss": {}}}
	page := popupPage{title: "Lazy popup", entries: []popupEntry{{value: "first"}, {value: "second"}},
		action: func(action string, _ int) (string, error) { return action, nil },
	}
	for range 2 {
		// A fresh callback must discover previously created rows in the bar.
		callback := newPopup("example", 2)
		batches, err := callback.page(page)
		require.NoError(t, err)
		require.NoError(t, callback.apply(t.Context(), bar, batches))
		require.Equal(t, "first", bar.props["example.row.0"]["label"])
		require.Equal(t, "on", bar.props["example"]["popup.drawing"])
		require.Len(t, bar.props, len(view.names())+5)
	}
	// Repair a partial creation without adding any of the existing rows again.
	delete(bar.props, "example.row.1")
	batches, err := view.page(page)
	require.NoError(t, err)
	require.NoError(t, view.apply(t.Context(), bar, batches))
	require.Equal(t, "second", bar.props["example.row.1"]["label"])
}

func TestUnitReusablePopupPage(t *testing.T) {
	view := newPopup("example", 2)
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	action := func(action string, page int) (string, error) { return fmt.Sprintf("%s %d", action, page), nil }
	page := popupPage{title: "Example", entries: []popupEntry{
		{key: "first", value: "unsafe\ntext\x00; $(false)", script: "trusted-action"},
		{value: "second"}, {key: "third", value: "last"},
	}, action: action}
	batches, err := view.page(page)
	require.NoError(t, err)
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	require.Equal(t, "unsafe text ; $(false)", bar.props["example.row.0"]["label"])
	require.Equal(t, "trusted-action", bar.props["example.row.0"]["click_script"])
	require.Equal(t, "page 1", bar.props["example.next"]["click_script"])
	require.Equal(t, "page 0", bar.props["example.refresh"]["click_script"])
	require.Contains(t, bar.props["example.dismiss"]["script"], "close 0")
	page.index = 999
	batches, err = view.page(page)
	require.NoError(t, err)
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	require.Equal(t, "last", bar.props["example.row.0"]["label"])
	require.Empty(t, bar.props["example.row.0"]["click_script"])
	require.Equal(t, "on", bar.props["example.row.1"]["drawing"], "blank rows keep the page height")
	require.Empty(t, bar.props["example.row.1"]["label"])
	require.Empty(t, bar.props["example.row.1"]["click_script"])
	require.Equal(t, "on", bar.props["example.dismiss"]["updates"])
	require.Contains(t, bar.props["example.dismiss"]["script"], "close 0")
	page.message = "Unavailable"
	batches, err = view.page(page)
	require.NoError(t, err)
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	require.Equal(t, "off", bar.props["example.row.0"]["drawing"])
	require.Equal(t, "Example", bar.props["example.title"]["label"])
	require.Equal(t, "Unavailable", bar.props["example.header"]["label"])
	page.action = func(string, int) (string, error) { return "", errors.New("cannot build callback") }
	_, err = view.page(page)
	require.Error(t, err)
}

func TestUnitPopupIconControlsAndStyleRecovery(t *testing.T) {
	view := cpuProcessPopup()
	view.rows = 1
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	page := popupPage{title: "Processes", header: popupEntry{key: "PID", value: "Process"},
		entries: []popupEntry{{key: "1", value: "first"}, {key: "2", value: "second"}, {key: "3", value: "third"}},
		action:  func(action string, index int) (string, error) { return fmt.Sprintf("%s %d", action, index), nil },
	}
	for index := range 3 {
		page.index = index
		batches, err := view.page(page)
		require.NoError(t, err)
		require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
		for _, control := range []struct{ name, icon, script string }{
			{"previous", icons.Previous, fmt.Sprintf("page %d", index-1)},
			{"next", icons.Next, fmt.Sprintf("page %d", index+1)},
			{"refresh", icons.Refresh, fmt.Sprintf("page %d", index)},
			{"close", icons.Close, "close 0"},
		} {
			props := bar.props[view.host+"."+control.name]
			if control.name == "previous" && index == 0 || control.name == "next" && index == 2 {
				require.Equal(t, "off", props["drawing"])
				require.Empty(t, props["click_script"])
				continue
			}
			require.Equal(t, control.icon, props["icon"])
			require.Equal(t, control.script, props["click_script"])
			require.Equal(t, settings.Sketchybar.IconFont+":Regular:14.0", props["icon.font"])
			require.Equal(t, "center", props["icon.align"])
			require.Equal(t, "off", props["label.drawing"])
			require.Empty(t, props["label"])
		}
	}
	// A reused native item must regain text styling after rendering an icon control.
	batches := view.control(nil, "row.0", icons.Back, "back")
	batches = view.hide(batches, "row.0")
	batches = view.row(batches, "row.0", popupEntry{key: "99", value: "process"})
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	props := bar.props[view.host+".row.0"]
	require.Equal(t, view.keyFont, props["icon.font"])
	require.Equal(t, "left", props["icon.align"])
	require.Equal(t, "on", props["label.drawing"])
	require.Equal(t, "off", props["background.drawing"])
	require.Empty(t, props["click_script"])
	page.message = "Unavailable"
	batches, err := view.page(page)
	require.NoError(t, err)
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	page.message = ""
	page.entries = page.entries[:1]
	batches, err = view.page(page)
	require.NoError(t, err)
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	require.Equal(t, "PID", bar.props[view.host+".header"]["icon"])
	require.Equal(t, "Process", bar.props[view.host+".header"]["label"])
	require.Equal(t, "off", bar.props[view.host+".previous"]["drawing"])
	require.Equal(t, "off", bar.props[view.host+".next"]["drawing"])
}

func TestUnitPopupDismissalLifecycle(t *testing.T) {
	view := newPopup("example", 2)
	require.Contains(t, view.init(nil), []string{"--add", "item", "example.dismiss", "popup.example",
		"--set", "example.dismiss", "drawing=off", "updates=off", "update_freq=0", "script=", "click_script=",
		"--subscribe", "example.dismiss", "mouse.exited.global"})
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	for _, closeScript := range []string{"printf first", "printf reopened"} {
		require.NoError(t, bar.Run(t.Context(), Flatten(view.open(nil, closeScript)...)))
		require.Equal(t, "on", bar.props["example"]["popup.drawing"])
		require.Equal(t, "on", bar.props["example.dismiss"]["updates"])
		script := bar.props["example.dismiss"]["script"]
		for _, sender := range []string{"", "forced", "routine", "mouse.exited", "mouse.entered.global", "mouse.exited.global"} {
			cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script)
			cmd.Env = append(os.Environ(), "SENDER="+sender)
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			if sender == "mouse.exited.global" {
				require.Equal(t, strings.TrimPrefix(closeScript, "printf "), string(out))
			} else {
				require.Empty(t, out)
			}
		}
		require.NoError(t, bar.Run(t.Context(), Flatten(view.close(nil)...)))
		require.Equal(t, "off", bar.props["example"]["popup.drawing"])
		require.Equal(t, "off", bar.props["example.dismiss"]["updates"])
		require.Empty(t, bar.props["example.dismiss"]["script"])
	}
}
