//go:build !darwin || !cgo

package popupwatch

func Sample() (Pointer, bool) { return Pointer{}, false }
