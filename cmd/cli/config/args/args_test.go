package args

import "testing"

func TestUnitEnvironment(t *testing.T) {
	info := `{"name":"a'b",
"value":1}`
	t.Setenv("INFO", info)
	if FromEnvironment().Info != info {
		t.Fatal("INFO changed")
	}
}
