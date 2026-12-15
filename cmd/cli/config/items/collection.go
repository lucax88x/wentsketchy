package items

import (
	"math"
	"time"

	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
)

const collectionTimeout = 3 * time.Second
const unavailable = "N/A"
const displayActive = "active"
const drawingOff = "off"

func refreshEvent(event string) bool {
	return event == events.Routine || event == events.Forced || event == events.SystemWoke || event == events.DisplayChange
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func setLabel(batches Batches, event, name, label string, properties ...string) Batches {
	row := s("--set", name)
	if event == events.DisplayChange {
		// Invalidate the destination display's cached text even if the reading is unchanged.
		// SketchyBar applies the entire batch before drawing.
		row = append(row, "label=")
	}
	row = append(row, "label="+label)
	return batch(batches, append(row, properties...))
}
