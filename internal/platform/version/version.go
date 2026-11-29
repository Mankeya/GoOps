// Package version exposes the build version of the GoOps binaries.
package version

// Version is the build version. Release builds set it with
// -ldflags "-X github.com/Mankeya/goops/internal/platform/version.Version=vX.Y.Z";
// local builds report "dev".
var Version = "dev"

// String returns the build version.
func String() string {
	return Version
}
