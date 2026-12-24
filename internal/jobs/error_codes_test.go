package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheContractNamesEveryErrorCode(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "contract", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(raw), "## Control results")
	section, _, _ = strings.Cut(section, "\n## ")
	if !found {
		t.Fatal("the contract has no section on control results")
	}
	for _, code := range errorCodes() {
		if !strings.Contains(section, "`"+code+"`") {
			t.Errorf("the contract does not name %s", code)
		}
	}
}
