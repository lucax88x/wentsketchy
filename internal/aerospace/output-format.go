package aerospace

import (
	"strings"
)

const (
	outputFormatAppBundleID  = "%{app-bundle-id}"
	outputFormatAppName      = "%{app-name}"
	outputFormatAppPid       = "%{app-pid}"
	outputFormatTab          = "%{tab}"
	outputFormatWindowID     = "%{window-id}"
	outputFormatWindowTitle  = "%{window-title}"
	outputFormatWorkspace    = "%{workspace}"
	outputFormatMonitorID    = "%{monitor-id}"
	outputFormatDisplayID    = "%{monitor-appkit-nsscreen-screens-id}"
	outputFormatMonitorName  = "%{monitor-name}"
	outputFormatRightPadding = "%{right-padding}"
	outputFormatNewline      = "%{newline}"
)

const outputFormatSeparator = "¬"

func windowOutputFormat() string {
	return strings.Join(
		[]string{
			outputFormatWindowID,
			outputFormatSeparator,
			outputFormatAppName,
			outputFormatSeparator,
		}, "",
	)
}

func fullWindowOutputFormat() string {
	return strings.Join(
		[]string{
			outputFormatWindowID,
			outputFormatSeparator,
			outputFormatAppName,
			outputFormatSeparator,
			outputFormatWorkspace,
			outputFormatSeparator,
			outputFormatMonitorID,
		}, "",
	)
}

func fullWorkspaceOutputFormat() string {
	return strings.Join(
		[]string{
			outputFormatWorkspace,
			outputFormatSeparator,
			outputFormatMonitorID,
			outputFormatSeparator,
			outputFormatDisplayID,
		}, "",
	)
}

func workspaceOutputFormat() string {
	return outputFormatWorkspace
}

func monitorOutputFormat() string {
	return outputFormatMonitorID
}
