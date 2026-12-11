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
	return &In{
		Name: os.Getenv("NAME"), Event: os.Getenv("SENDER"), Info: os.Getenv("INFO"),
		Button: os.Getenv("BUTTON"), Modifier: os.Getenv("MODIFIER"),
	}
}
func BuildEvent() (string, error) {
	return BuildCommand("update")
}

// BuildCommand quotes every callback argument so widget data cannot become shell code.
func BuildCommand(command string, argv ...string) (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
	parts := []string{"exec", quote(path), quote(command)}
	for _, arg := range argv {
		parts = append(parts, quote(arg))
	}
	return strings.Join(parts, " "), nil
}
