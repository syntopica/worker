package auth

import "path/filepath"

// tokenPath is where a principal's plain token is kept.
func tokenPath(dir, name string) string {
	return filepath.Join(dir, "tokens", name+".token")
}
