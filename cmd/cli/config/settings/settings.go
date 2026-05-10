package settings

import "github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"

type AerospaceSettings struct {
	Padding *int

	WorkspaceBackgroundColor        string
	WorkspaceColor                  string
	WorkspaceFocusedBackgroundColor string
	WorkspaceFocusedColor           string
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
	BarBorderWidth      *int
	Aerospace           AerospaceSettings
}

//nolint:gochecknoglobals // ok
var Sketchybar = Settings{
	BarBackgroundColor:  colors.Transparent,
	BarHeight:           pointer(40),
	BarMargin:           pointer(0),
	BarTransitionTime:   "0",
	ItemHeight:          pointer(30),
	ItemSpacing:         pointer(2),
	ItemRadius:          pointer(45),
	IconPadding:         pointer(12),
	ItemBackgroundColor: colors.Transparent,
	ItemBorderColor:     colors.WhiteA05,
	ItemBorderWidth:     pointer(3),
	LabelColor:          colors.White,
	LabelFont:           FontLabel,
	LabelFontKind:       "Medium",
	LabelFontSize:       "16.0",
	IconColor:           colors.White,
	IconFont:            FontIcon,
	IconFontKind:        "Bold",
	IconFontSize:        "18.0",
	IconStripFont:       FontAppIcon,
	BarBorderWidth:      pointer(0),
	Aerospace: AerospaceSettings{
		Padding:                         pointer(8),
		WorkspaceBackgroundColor:        colors.Transparent,
		WorkspaceColor:                  colors.WhiteA05,
		WorkspaceFocusedBackgroundColor: colors.White,
		WorkspaceFocusedColor:           colors.Black,
		WindowColor:                     colors.WhiteA05,
		WindowFocusedColor:              colors.White,
		TransitionTime:                  "5",
	},
}

func pointer(i int) *int {
	return &i
}
