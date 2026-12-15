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

// Palette holds the status and accent colors widgets use for state.
type Palette struct {
	Red     string
	Green   string
	Blue    string
	Yellow  string
	Orange  string
	Magenta string
	// Battery runs from full to empty.
	Battery [5]string
}

type Settings struct {
	// Theme names the preset these settings were resolved from.
	Theme string
	// Style controls how widget frames are drawn.
	Style Style
	// AccentColor marks focus; OnAccentColor is legible on top of it.
	AccentColor   string
	OnAccentColor string
	// StripColor fills the merged style's strips.
	StripColor          string
	BarBackgroundColor  string
	BarBorderColor      string
	BarBorderWidth      *int
	BarCornerRadius     *int
	BarBlurRadius       *int
	BarYOffset          *int
	BarHeight           *int
	BarMargin           *int
	BarTransitionTime   string
	ItemHeight          *int
	ItemSpacing         *int
	ItemRadius          *int
	ItemBackgroundColor string
	ItemBorderColor     string
	ItemBorderWidth     *int
	// SurfaceColor fills widget cards and popups; empty derives it from the foreground.
	SurfaceColor  string
	Palette       Palette
	IconPadding   *int
	LabelColor    string
	LabelFont     string
	LabelFontKind string
	LabelFontSize string
	IconColor     string
	IconFont      string
	IconFontKind  string
	IconFontSize  string
	IconStripFont string
	Aerospace     AerospaceSettings
}

//nolint:gochecknoglobals // ok
var Sketchybar = Defaults()

// Defaults returns a fresh settings value so configuration overrides cannot leak between loads.
func Defaults() Settings {
	return Settings{
		Theme:               DefaultTheme,
		Style:               Styles()[0],
		AccentColor:         colors.White,
		OnAccentColor:       colors.Black1,
		StripColor:          colors.WhiteA40,
		BarBackgroundColor:  colors.WhiteA40,
		BarBorderColor:      colors.Transparent,
		BarBorderWidth:      pointer(0),
		BarCornerRadius:     pointer(0),
		BarBlurRadius:       pointer(0),
		BarYOffset:          pointer(0),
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
		Palette: Palette{
			Red: colors.Red, Green: colors.Green, Blue: colors.Blue,
			Yellow: colors.Yellow, Orange: colors.Orange, Magenta: colors.Magenta,
			Battery: [5]string{colors.Battery1, colors.Battery2, colors.Battery3, colors.Battery4, colors.Battery5},
		},
		LabelColor:    colors.White,
		LabelFont:     FontLabel,
		LabelFontKind: "Semibold",
		LabelFontSize: "14.0",
		IconColor:     colors.White,
		IconFont:      FontIcon,
		IconFontKind:  "Bold",
		IconFontSize:  "16.0",
		IconStripFont: FontAppIcon,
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
