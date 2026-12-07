package args

import (
	"os"
	"strings"
)

type In struct {
	// the item name
	Name string `json:"name"`
	// the event
	Event    string `json:"event"`
	Info     string `json:"info"`
	Button   string `json:"button"`
	Modifier string `json:"modifier"`
}

func FromEnvironment() *In {
	return &In{Name: os.Getenv("NAME"), Event: os.Getenv("SENDER"), Info: os.Getenv("INFO"), Button: os.Getenv("BUTTON"), Modifier: os.Getenv("MODIFIER")}
}
func BuildEvent() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return "exec '" + strings.ReplaceAll(path, "'", "'\"'\"'") + "' update", nil
}
