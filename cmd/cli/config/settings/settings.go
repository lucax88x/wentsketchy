package settings

import "github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"

type AerospaceSettings struct {
	Padding *int

	WorkspaceBackgroundColor        string
	WorkspaceColor                  string
	WorkspaceFocusedBackgroundColor string
	WorkspaceFocusedColor           string
	WorkspaceBorderColor            string
	WorkspaceFocusedBorderColor     string
	WindowColor                     string
	WindowFocusedColor              string
	TransitionTime                  string
}

type Settings struct {
	BarBackgroundColor  string
	BarHeight           *int
	BarMargin           *int
	BarTransitionTime   string
	ItemHeight          *int
	ItemSpacing         *int
	ItemRadius          *int
	ItemBackgroundColor string
	ItemBorderColor     string
	ItemBorderWidth     *int
	IconPadding         *int
	LabelColor          string
	LabelFont           string
	LabelFontKind       string
	LabelFontSize       string
	IconColor           string
	IconFont            string
	IconFontKind        string
	IconFontSize        string
	IconStripFont       string
	Aerospace           AerospaceSettings
}

//nolint:gochecknoglobals // ok
var Sketchybar = Defaults()

// Defaults returns a fresh settings value so configuration overrides cannot leak between loads.
func Defaults() Settings {
	return Settings{
		BarBackgroundColor:  colors.WhiteA40,
		BarHeight:           pointer(35),
		BarMargin:           pointer(0),
		BarTransitionTime:   "60",
		ItemHeight:          pointer(25),
		ItemSpacing:         pointer(6),
		ItemRadius:          pointer(9),
		IconPadding:         pointer(8),
		ItemBackgroundColor: colors.Transparent,
		ItemBorderColor:     colors.White,
		ItemBorderWidth:     pointer(1),
		LabelColor:          colors.White,
		LabelFont:           FontLabel,
		LabelFontKind:       "Semibold",
		LabelFontSize:       "14.0",
		IconColor:           colors.White,
		IconFont:            FontIcon,
		IconFontKind:        "Bold",
		IconFontSize:        "16.0",
		IconStripFont:       FontAppIcon,
		Aerospace: AerospaceSettings{
			Padding:                         pointer(6),
			WorkspaceBackgroundColor:        colors.WhiteA40,
			WorkspaceColor:                  colors.Black1A40,
			WorkspaceFocusedBackgroundColor: colors.White,
			WorkspaceFocusedColor:           colors.Black1,
			WorkspaceBorderColor:            colors.WhiteA40,
			WorkspaceFocusedBorderColor:     colors.White,
			WindowColor:                     colors.WhiteA40,
			WindowFocusedColor:              colors.Orange,
			TransitionTime:                  "15",
		},
	}
}

func pointer(i int) *int {
	return &i
}
