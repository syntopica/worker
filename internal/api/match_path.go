package api

import (
	"net/url"
	"strings"
)

func matchPath(pattern string, parts []string) (string, bool) {
	segments := strings.Split(pattern, "/")
	if len(segments) != len(parts) {
		return "", false
	}
	var id string
	for i, segment := range segments {
		if segment == "*" {
			unescaped, err := url.PathUnescape(parts[i])
			if err != nil {
				return "", false
			}
			id = unescaped
		} else if segment != parts[i] {
			return "", false
		}
	}
	return id, true
}
