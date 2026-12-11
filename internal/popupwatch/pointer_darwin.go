//go:build darwin && cgo

package popupwatch

/*
#cgo LDFLAGS: -framework CoreGraphics
#include <CoreGraphics/CoreGraphics.h>

static int popup_pointer(double *x, double *y, int *pressed) {
  CGEventRef event = CGEventCreate(NULL);
  if (!event) return 0;
  CGPoint point = CGEventGetLocation(event);
  CFRelease(event);
  *x = point.x;
  *y = point.y;
  *pressed = CGEventSourceButtonState(kCGEventSourceStateCombinedSessionState, kCGMouseButtonLeft)
          || CGEventSourceButtonState(kCGEventSourceStateCombinedSessionState, kCGMouseButtonRight)
          || CGEventSourceButtonState(kCGEventSourceStateCombinedSessionState, kCGMouseButtonCenter);
  return 1;
}
*/
import "C"

// Sample reads current pointer state without installing an event tap or capturing input.
func Sample() (Pointer, bool) {
	var x, y C.double
	var pressed C.int
	if C.popup_pointer(&x, &y, &pressed) == 0 {
		return Pointer{}, false
	}
	return Pointer{Point: Point{X: float64(x), Y: float64(y)}, Pressed: pressed != 0}, true
}
