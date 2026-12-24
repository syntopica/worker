package auth

import "regexp"

// validName keeps a principal's name safe as a file name.
var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
