//go:build !darwin || !cgo

package textwidth

// Measure estimates glyph widths when CoreText is unavailable.
func Measure(text, _, _ string, size float64) int {
	return estimate(text, size)
}
