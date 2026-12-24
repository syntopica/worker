package auth

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

// writePrincipals replaces the listing of token hashes.
func writePrincipals(dir string, principals map[string]entry) error {
	listing, err := json.MarshalIndent(principals, "", "  ")
	if err != nil {
		return fmt.Errorf("encode principals: %w", err)
	}

	return writePrivateFile(filepath.Join(dir, "principals.json"), listing)
}
