package textwidth

import (
	"math"
	"unicode"
)

func estimate(text string, size float64) int {
	width := 0.0
	for _, char := range text {
		switch {
		case unicode.Is(unicode.Mn, char):
		case unicode.Is(unicode.Han, char) || unicode.Is(unicode.Hangul, char) || char > 0xffff:
			width += size
		default:
			width += size * 0.6
		}
	}
	return int(math.Ceil(width)) + 1
}
