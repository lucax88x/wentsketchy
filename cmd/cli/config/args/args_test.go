package args_test

import (
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
)

func TestUnitEnvironment(t *testing.T) {
	info := `{"name":"a'b",
"value":1}`
	t.Setenv("INFO", info)
	if args.FromEnvironment().Info != info {
		t.Fatal("INFO changed")
	}
}
