package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//nolint:paralleltest // newInstance sets the environment.
func TestAnUnknownConfigurationFieldIsNamed(t *testing.T) {
	root := newInstance(t, "127.0.0.1:0")
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"privcy":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, stderr := invoke(t, "", "status"); !strings.Contains(stderr, `unknown field "privcy"`) {
		t.Errorf("status = %q, want the field named", stderr)
	}
}

//nolint:paralleltest // newInstance sets the environment.
func TestAnInvalidConfigurationSaysWhy(t *testing.T) {
	root := newInstance(t, "127.0.0.1:0")
	path := filepath.Join(root, "config.json")
	rest := `"models":{},"queues":{},"nodes":{},"producers":{}`
	cases := map[string]string{
		`{"models":{}}`:                                                  "models, queues, nodes and producers are required",
		`{"listen":"0.0.0.0:8765",` + rest + `}`:                         "listen is not a loopback address",
		`{"listen":"localhost",` + rest + `}`:                            "listen must be an address and a port number",
		`{"privacy":{"secrt":{"executors":[],"trust":[]}},` + rest + `}`: `unknown class: "secrt"`,
		`{"max_split":"private text",` + rest + `}`:                      "max_split has the wrong type",
		`private text`: "config.json is not valid JSON",
	}

	for content, want := range cases {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, _, stderr := invoke(t, "", "status"); !strings.Contains(stderr, want) || strings.Contains(stderr, "private text") {
			t.Errorf("%s: status = %q, want %q", content, stderr, want)
		}
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	if _, _, stderr := invoke(t, "", "status"); !strings.Contains(stderr, "config.json cannot be read") || strings.Contains(stderr, root) {
		t.Errorf("status = %q, want the file named without its path", stderr)
	}
}
