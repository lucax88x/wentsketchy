package items

import (
	"math"
	"time"

	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
)

const collectionTimeout = 3 * time.Second
const unavailable = "N/A"
const displayActive = "active"
const drawingOff = "off"

func periodicEvent(event string) bool {
	return event == events.Routine || event == events.Forced || event == events.SystemWoke
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func setLabel(batches Batches, name, label string) Batches {
	opts := sketchybar.ItemOptions{Label: sketchybar.ItemLabelOptions{Value: label}}
	return batch(batches, m(s("--set", name), opts.ToArgs()))
}
