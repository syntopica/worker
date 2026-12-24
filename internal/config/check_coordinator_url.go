package config

import (
	"errors"
	"net/url"
)

var errCoordinatorURL = errors.New("coordinator_url must be https, or http on a loopback host")

// checkCoordinatorURL refuses a coordinator address that would carry the node's
// token and job content in clear; empty means the listen address.
func checkCoordinatorURL(address string) error {
	if address == "" {
		return nil
	}

	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" {
		return errCoordinatorURL
	}

	if parsed.Scheme == "https" || parsed.Scheme == "http" && loopback(parsed.Hostname()) {
		return nil
	}

	return errCoordinatorURL
}
