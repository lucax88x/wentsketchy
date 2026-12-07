package homedir

import (
	"os"
	"path/filepath"
)

func Get() (string, error) {
	if dir := os.Getenv("CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return ".", nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".config", "sketchybar"), err
}
