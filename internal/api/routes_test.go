package api

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

func TestTheContractTableListsEveryRoute(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile("../../contract/README.md")
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile("(?m)^\\| (GET|POST) \\| `/([^`]+)` \\| (producer|node|admin) \\|")
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	served := make([]string, 0, len(routes()))
	documented := make([]string, 0, len(routes()))
	for _, match := range row.FindAllStringSubmatch(string(text), -1) {
		documented = append(documented, match[1]+" "+parameter.ReplaceAllString(match[2], "*")+" "+match[3])
	}
	for _, route := range routes() {
		served = append(served, route.method+" "+route.path+" "+route.role)
	}
	slices.Sort(documented)
	slices.Sort(served)
	if !slices.Equal(documented, served) {
		t.Errorf("contract/README.md lists\n%q\nthe coordinator serves\n%q", documented, served)
	}
}
