package config

import (
	"errors"
	"net/url"
)

var errOllamaURL = errors.New("ollama_url must be http or https on a loopback host")

// checkOllamaURL refuses a model server on another machine: the privacy
// classes trust the local executor because content does not leave its node.
// Empty means the node has no model server.
func checkOllamaURL(address string) error {
	if address == "" {
		return nil
	}

	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || !loopback(parsed.Hostname()) {
		return errOllamaURL
	}

	return nil
}
