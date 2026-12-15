package settings

import (
	"slices"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
)

// DefaultStyle keeps the original outlined, rounded cards.
const DefaultStyle = "outlined"

// Style controls how widget frames are drawn, independently of the theme's colors.
type Style struct {
	Name        string
	Description string
	// Fill paints widget cards with the theme's surface color.
	Fill bool
	// Border outlines widget cards with the configured border width.
	Border bool
	// Square drops the corner radius of widget cards.
	Square bool
	// Underline replaces each card with a thin line under the widget.
	Underline bool
	// Merged draws one rounded strip behind each bar position instead of cards.
	Merged bool
	// IconBlocks puts each card's icon on a solid block of an accent color.
	IconBlocks bool
}

// Styles lists the built-in frame styles in menu order.
func Styles() []Style {
	return []Style{
		{Name: DefaultStyle, Description: "Rounded cards with outlines (original)", Fill: true, Border: true},
		{Name: "borderless", Description: "Rounded filled cards, no outlines", Fill: true},
		{Name: "underline", Description: "No cards, a line under each widget", Underline: true},
		{Name: "blocks", Description: "Square tiles with colored icon blocks", Fill: true, Square: true, IconBlocks: true},
		{Name: "merged", Description: "One strip per side, underlined workspace", Merged: true},
	}
}

// StyleNames lists the built-in style names in menu order.
func StyleNames() []string {
	styles := Styles()
	names := make([]string, 0, len(styles))
	for _, style := range styles {
		names = append(names, style.Name)
	}
	return names
}

// LookupStyle finds a built-in style by name, ignoring case and surrounding space.
func LookupStyle(name string) (Style, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	styles := Styles()
	index := slices.IndexFunc(styles, func(style Style) bool { return style.Name == name })
	if index < 0 {
		return Style{}, false
	}
	return styles[index], true
}

// Lined reports whether workspaces and widgets are marked by lines rather than cards.
func (style Style) Lined() bool {
	return style.Underline || style.Merged
}

// Apply records the style and adapts the colors that depend on the frame shape.
// Apply it after the theme, so it can reuse the theme's colors.
func (style Style) Apply(base Settings) Settings {
	base.Style = style
	if style.Lined() {
		// Workspaces become plain labels; the focused one is underlined in the accent color.
		base.Aerospace.WorkspaceBackgroundColor = colors.Transparent
		base.Aerospace.WorkspaceBorderColor = colors.Transparent
		base.Aerospace.WorkspaceFocusedBorderColor = colors.Transparent
		base.Aerospace.WorkspaceFocusedBackgroundColor = base.AccentColor
		base.Aerospace.WorkspaceFocusedColor = base.LabelColor
	}
	if style.Merged {
		// The bar becomes see-through; its color moves to the strips.
		base.StripColor = base.BarBackgroundColor
		base.BarBackgroundColor = colors.Transparent
		base.BarBlurRadius = pointer(0)
		base.BarBorderWidth = pointer(0)
	}
	return base
}
