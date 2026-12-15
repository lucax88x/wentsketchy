//nolint:testpackage // Verify the off-screen first draw through the shared popup fakes.
package items

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnitPopupPrewarmOpensOffscreenAndCloses(t *testing.T) {
	view := newPopup("prewarm", 3)
	bar := &recordingPopupBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{"prewarm": {}}}}
	require.NoError(t, view.prewarm(t.Context(), bar))
	for _, name := range view.names() {
		require.Contains(t, bar.props, "prewarm."+name)
	}
	require.Len(t, bar.runs, 3)
	require.Contains(t, bar.runs[0], "popup.y_offset="+popupOffscreen+" popup.drawing=on")
	require.Contains(t, bar.runs[0], "--set prewarm.row.2 drawing=on")
	require.Contains(t, bar.runs[0], "--set prewarm.close drawing=on")
	require.Equal(t, "off", bar.props["prewarm"]["popup.drawing"])
	require.Equal(t, "0", bar.props["prewarm"]["popup.y_offset"])
	require.Equal(t, "off", bar.props["prewarm.dismiss"]["updates"])
}

func TestUnitPopupPrewarmLeavesOpenAndMissingPopups(t *testing.T) {
	view := newPopup("prewarm", 3)
	open := &recordingPopupBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{
		"prewarm": {"popup.drawing": "on"},
	}}}
	require.NoError(t, view.prewarm(t.Context(), open))
	require.Empty(t, open.runs)
	missing := &recordingPopupBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{"other": {}}}}
	require.NoError(t, view.prewarm(t.Context(), missing))
	require.Empty(t, missing.runs)
}

func TestUnitPrewarmedPopupsHaveFixedHosts(t *testing.T) {
	for _, view := range prewarmedPopups() {
		require.False(t, isHerdrHost(view.host), view.host)
		require.False(t, strings.HasPrefix(view.host, "herdr."), view.host)
	}
}
