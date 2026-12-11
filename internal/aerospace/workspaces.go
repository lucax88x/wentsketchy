package aerospace

type FullWorkspace struct {
	ID        WorkspaceID
	MonitorID MonitorID
	DisplayID int // macOS screen index used by SketchyBar, independent of AeroSpace's monitor ID.
}
