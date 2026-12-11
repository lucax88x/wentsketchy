package popupwatch

// Point and Rect use global screen coordinates, matching SketchyBar's queries.
type Point struct{ X, Y float64 }

type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (rect Rect) Contains(point Point) bool {
	return point.X >= rect.X && point.Y >= rect.Y && point.X < rect.X+rect.Width && point.Y < rect.Y+rect.Height
}

type Pointer struct {
	Point
	Pressed bool
}

type Entry struct {
	Host   string `json:"host"`
	Width  int    `json:"width"`
	Bounds []Rect `json:"bounds"`
}
