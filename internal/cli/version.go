package cli

import "runtime/debug"

// version is the module version the Go toolchain stamped into the binary: a tag
// or a pseudo-version of the checkout it was built from.
func version() string {
	if build, ok := debug.ReadBuildInfo(); ok && build.Main.Version != "" {
		return build.Main.Version
	}
	return "(devel)"
}
