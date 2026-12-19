// Package buildinfo holds version metadata injected at link time.
package buildinfo

// Version is overridden via -ldflags during release builds.
var Version = "0.1.0-dev"
