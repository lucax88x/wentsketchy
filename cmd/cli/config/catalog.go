package config

import (
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
)

// Requirement prefixes used in WidgetInfo.Requires, read by install.zsh:
//
//	cmd:<name>      an executable on PATH
//	app:<name>      an app in /Applications or ~/Applications
//	font:<name>     an installed font
//	helper:<name>   an optional Wentsketchy helper app (menu, wifi)
//	perm:<name>     a macOS privacy permission the launcher may need
//	min:<cmd>=<v>   a minimum version of an executable
const (
	requireAerospace     = "cmd:aerospace"
	requireAerospaceMin  = "min:aerospace=0.21.0"
	requireAccessibility = "perm:Accessibility"
	requireAutomation    = "perm:Automation"
	requireIconFont      = "font:" + settings.FontIcon
	requireAppFont       = "font:" + settings.FontAppIcon
	// requireMenu marks widgets whose click opens a menu drawn by Wentsketchy Menu.app.
	requireMenu = "helper:menu"
)

const (
	positionLeft = "left"
	dateWidget   = "date"
)

// WidgetInfo describes a widget for the installer and documentation.
type WidgetInfo struct {
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Requires []string `json:"requires"`
}

// ThemeInfo carries a theme's resolved colors as 0xAARRGGBB values.
type ThemeInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Background  string `json:"background"`
	Surface     string `json:"surface"`
	Border      string `json:"border"`
	Foreground  string `json:"foreground"`
	Accent      string `json:"accent"`
	Floating    bool   `json:"floating"`
}

// StyleInfo names a frame style.
type StyleInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Catalog lists everything config.yaml can choose from.
type Catalog struct {
	Positions []string     `json:"positions"`
	Themes    []ThemeInfo  `json:"themes"`
	Styles    []StyleInfo  `json:"styles"`
	Widgets   []WidgetInfo `json:"widgets"`
}

// Positions lists the bar position keys of config.yaml in layout order.
func Positions() []string {
	return []string{positionLeft, "left_notch", "center", "right_notch", "right"}
}

// Widgets lists every built-in widget. A test keeps it in sync with the registry.
func Widgets() []WidgetInfo {
	return []WidgetInfo{
		{Name: "main_icon", Summary: "Apple icon; click for the theme and style menu", Requires: []string{requireIconFont, requireMenu}},
		{Name: "aerospace", Summary: "AeroSpace workspaces with app icons and shortcut help",
			Requires: []string{requireAerospace, requireAerospaceMin, requireAppFont, requireIconFont, requireMenu}},
		{Name: "front_app", Summary: "Name of the focused application", Requires: []string{}},
		{Name: dateWidget, Summary: "Weekday, date and time; click for a month calendar",
			Requires: []string{requireIconFont, requireMenu}},
		{Name: "battery", Summary: "Charge percentage and level icon", Requires: []string{requireIconFont}},
		{Name: "cpu", Summary: "CPU load with user/system graphs; click for top processes",
			Requires: []string{requireIconFont, requireMenu}},
		{Name: "sensors", Summary: "Temperatures and fan speed; click for TG Pro",
			Requires: []string{"app:Stats", requireIconFont, requireAccessibility}},
		{Name: "wifi", Summary: "Wi-Fi network; click for the native chooser, right-click for details",
			Requires: []string{requireIconFont, requireAccessibility, requireAutomation, "helper:wifi", requireMenu}},
		{Name: "bluetooth", Summary: "Connected Bluetooth device; click for the native menu",
			Requires: []string{requireIconFont, requireAccessibility, requireAutomation}},
		{Name: "audio", Summary: "Output volume; click for the native Sound menu",
			Requires: []string{requireIconFont, requireAccessibility, requireAutomation}},
		{Name: "controls", Summary: "Wi-Fi, Bluetooth and audio in one card (replaces the three)",
			Requires: []string{requireIconFont, requireAccessibility, requireAutomation, "helper:wifi"}},
		{Name: "vpn", Summary: "GlobalProtect / FortiClient connection status",
			Requires: []string{requireAccessibility}},
		{Name: "herdr", Summary: "Herdr Core agents and their status",
			Requires: []string{"cmd:hc", requireIconFont, requireMenu}},
	}
}

// NewCatalog resolves the built-in themes, styles and widgets.
func NewCatalog() Catalog {
	themes := settings.Themes()
	themeInfos := make([]ThemeInfo, 0, len(themes))
	for _, theme := range themes {
		applied := theme.Apply(settings.Defaults())
		surface := applied.SurfaceColor
		if surface == "" {
			surface = applied.Aerospace.WorkspaceBackgroundColor
		}
		themeInfos = append(themeInfos, ThemeInfo{
			Name:        theme.Name,
			Description: theme.Description,
			Background:  applied.BarBackgroundColor,
			Surface:     surface,
			Border:      applied.ItemBorderColor,
			Foreground:  applied.LabelColor,
			Accent:      applied.AccentColor,
			Floating:    theme.Floating,
		})
	}
	styles := settings.Styles()
	styleInfos := make([]StyleInfo, 0, len(styles))
	for _, style := range styles {
		styleInfos = append(styleInfos, StyleInfo{Name: style.Name, Description: style.Description})
	}
	return Catalog{Positions: Positions(), Themes: themeInfos, Styles: styleInfos, Widgets: Widgets()}
}
