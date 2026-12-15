package settings

import (
	"slices"
	"strings"
)

// DefaultTheme keeps the original translucent look.
const DefaultTheme = "default"

// Theme is a preset of colors and bar geometry. Explicit colors and border
// settings in config.yaml still apply on top of the selected theme.
type Theme struct {
	Name        string
	Description string
	// Background fills the bar; Surface fills widget cards, unfocused workspaces and popups.
	Background string
	Surface    string
	Border     string
	Foreground string
	// Muted colors unfocused workspace labels and window icons.
	Muted string
	// Accent fills the focused workspace, whose label uses OnAccent.
	Accent   string
	OnAccent string
	// Highlight colors the focused application's window icons.
	Highlight string
	Palette   Palette
	// Geometry: a floating bar is inset from the screen edges with rounded corners.
	Floating    bool
	Radius      int
	BorderWidth int
	Blur        int
}

// Themes lists the built-in presets in menu order.
func Themes() []Theme {
	return []Theme{
		{Name: DefaultTheme, Description: "Translucent light glass (original)"},
		{
			Name: "catppuccin-mocha", Description: "Catppuccin Mocha, solid and soft",
			Background: hex("1e1e2e"), Surface: hex("313244"), Border: hex("45475a"), Foreground: hex("cdd6f4"),
			Muted: hex("9399b2"), Accent: hex("cba6f7"), OnAccent: hex("1e1e2e"), Highlight: hex("fab387"),
			Palette:     palette("f38ba8", "a6e3a1", "89b4fa", "f9e2af", "fab387", "cba6f7"),
			Radius:      9,
			BorderWidth: 1,
		},
		{
			Name: "catppuccin-latte", Description: "Catppuccin Latte, light",
			Background: hex("eff1f5"), Surface: hex("dce0e8"), Border: hex("bcc0cc"), Foreground: hex("4c4f69"),
			Muted: hex("7c7f93"), Accent: hex("8839ef"), OnAccent: hex("eff1f5"), Highlight: hex("fe640b"),
			Palette:     palette("d20f39", "40a02b", "1e66f5", "df8e1d", "fe640b", "8839ef"),
			Radius:      9,
			BorderWidth: 1,
		},
		{
			Name: "tokyo-night", Description: "Tokyo Night, floating",
			Background: hex("1a1b26"), Surface: hex("24283b"), Border: hex("414868"), Foreground: hex("c0caf5"),
			Muted: hex("a9b1d6"), Accent: hex("7aa2f7"), OnAccent: hex("1a1b26"), Highlight: hex("ff9e64"),
			Palette:  palette("f7768e", "9ece6a", "7aa2f7", "e0af68", "ff9e64", "bb9af7"),
			Floating: true, Radius: 10, BorderWidth: 1,
		},
		{
			Name: "nord", Description: "Nord, arctic and calm",
			Background: hex("2e3440"), Surface: hex("3b4252"), Border: hex("4c566a"), Foreground: hex("eceff4"),
			Muted: alpha("d8dee9", "b3"), Accent: hex("88c0d0"), OnAccent: hex("2e3440"), Highlight: hex("ebcb8b"),
			Palette:     palette("bf616a", "a3be8c", "81a1c1", "ebcb8b", "d08770", "b48ead"),
			Radius:      6,
			BorderWidth: 1,
		},
		{
			Name: "gruvbox", Description: "Gruvbox dark, warm and square",
			Background: hex("282828"), Surface: hex("3c3836"), Border: hex("504945"), Foreground: hex("ebdbb2"),
			Muted: hex("a89984"), Accent: hex("fabd2f"), OnAccent: hex("282828"), Highlight: hex("fe8019"),
			Palette:     palette("fb4934", "b8bb26", "83a598", "fabd2f", "fe8019", "d3869b"),
			Radius:      3,
			BorderWidth: 1,
		},
		{
			Name: "dracula", Description: "Dracula, vivid",
			Background: hex("282a36"), Surface: hex("44475a"), Border: hex("6272a4"), Foreground: hex("f8f8f2"),
			Muted: alpha("f8f8f2", "99"), Accent: hex("bd93f9"), OnAccent: hex("282a36"), Highlight: hex("ff79c6"),
			Palette:     palette("ff5555", "50fa7b", "8be9fd", "f1fa8c", "ffb86c", "ff79c6"),
			Radius:      9,
			BorderWidth: 1,
		},
		{
			Name: "rose-pine", Description: "Rosé Pine, floating",
			Background: hex("191724"), Surface: hex("26233a"), Border: hex("403d52"), Foreground: hex("e0def4"),
			Muted: hex("908caa"), Accent: hex("ebbcba"), OnAccent: hex("191724"), Highlight: hex("f6c177"),
			Palette:  palette("eb6f92", "9ccfd8", "3e8fb0", "f6c177", "ea9a97", "c4a7e7"),
			Floating: true, Radius: 12, BorderWidth: 1,
		},
		{
			Name: "glass", Description: "Dark glass, blurred and borderless",
			Background: alpha("000000", "40"), Surface: alpha("ffffff", "1f"), Border: alpha("ffffff", "26"),
			Foreground: hex("ffffff"), Muted: alpha("ffffff", "a6"), Accent: alpha("ffffff", "e6"),
			OnAccent: hex("1e1e2e"), Highlight: hex("f5a97f"),
			Palette:  palette("ed8796", "a6da95", "8aadf4", "eed49f", "f5a97f", "c6a0f6"),
			Floating: true, Radius: 12, BorderWidth: 0, Blur: 30,
		},
	}
}

// ThemeNames lists the built-in theme names in menu order.
func ThemeNames() []string {
	themes := Themes()
	names := make([]string, 0, len(themes))
	for _, theme := range themes {
		names = append(names, theme.Name)
	}
	return names
}

// LookupTheme finds a built-in theme by name, ignoring case and surrounding space.
func LookupTheme(name string) (Theme, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	themes := Themes()
	index := slices.IndexFunc(themes, func(theme Theme) bool { return theme.Name == name })
	if index < 0 {
		return Theme{}, false
	}
	return themes[index], true
}

// Apply returns base restyled by the theme. The default theme leaves base unchanged.
func (theme Theme) Apply(base Settings) Settings {
	base.Theme = theme.Name
	if theme.Name == DefaultTheme {
		return base
	}
	base.BarBackgroundColor = theme.Background
	base.SurfaceColor = theme.Surface
	base.ItemBorderColor = theme.Border
	base.ItemBorderWidth = pointer(theme.BorderWidth)
	base.ItemRadius = pointer(theme.Radius)
	base.LabelColor = theme.Foreground
	base.IconColor = theme.Foreground
	base.Palette = theme.Palette
	base.AccentColor = theme.Accent
	base.OnAccentColor = theme.OnAccent
	base.BarBlurRadius = pointer(theme.Blur)
	if theme.Floating {
		base.BarMargin = pointer(8)
		base.BarYOffset = pointer(4)
		base.BarCornerRadius = pointer(theme.Radius + 2)
		base.BarBorderWidth = pointer(theme.BorderWidth)
		base.BarBorderColor = theme.Border
	}
	base.Aerospace.WorkspaceBackgroundColor = theme.Surface
	base.Aerospace.WorkspaceColor = theme.Muted
	base.Aerospace.WorkspaceFocusedBackgroundColor = theme.Accent
	base.Aerospace.WorkspaceFocusedColor = theme.OnAccent
	base.Aerospace.WorkspaceBorderColor = theme.Border
	base.Aerospace.WorkspaceFocusedBorderColor = theme.Accent
	base.Aerospace.WindowColor = theme.Muted
	base.Aerospace.WindowFocusedColor = theme.Highlight
	return base
}

func hex(rgb string) string {
	return alpha(rgb, "ff")
}

func alpha(rgb, opacity string) string {
	return "0x" + opacity + rgb
}

func palette(red, green, blue, yellow, orange, magenta string) Palette {
	return Palette{
		Red: hex(red), Green: hex(green), Blue: hex(blue),
		Yellow: hex(yellow), Orange: hex(orange), Magenta: hex(magenta),
		Battery: [5]string{hex(green), hex(green), hex(yellow), hex(orange), hex(red)},
	}
}
