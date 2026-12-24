package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
)

const (
	tokenBytes = 32
	privateDir = 0o700
)

// AddPrincipal creates or replaces a principal and returns its plain token.
// Only the token's SHA-256 is stored in principals.json; the token itself is
// written once to tokens/<name>.token, owner-only.
func AddPrincipal(dir, kind, name string) (string, error) {
	if !validName.MatchString(name) {
		return "", ErrInvalidName
	}
	raw := make([]byte, tokenBytes)
	_, _ = rand.Read(raw) // never fails: it aborts the process instead
	token := base64.RawURLEncoding.EncodeToString(raw)
	principals, err := loadPrincipals(dir)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(token))
	principals[name] = entry{Kind: kind, SHA256: hex.EncodeToString(sum[:])}
	tokens := filepath.Join(dir, "tokens")
	err = os.MkdirAll(tokens, privateDir)
	if err == nil {
		err = os.Chmod(tokens, privateDir)
	}
	if err == nil {
		err = writePrivateFile(tokenPath(dir, name), []byte(token))
	}
	if err == nil {
		err = writePrincipals(dir, principals)
	}
	if err != nil {
		return "", err
	}
	return token, nil
}
