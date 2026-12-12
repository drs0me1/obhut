// Package buildinfo carries the version string injected at build time.
package buildinfo

// Version is set with -ldflags "-X .../buildinfo.Version=x.y.z".
var Version = "0.1.0-dev"
