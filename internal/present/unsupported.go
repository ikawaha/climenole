//go:build !darwin && !linux && !windows

package present

// flapper is for macOS, Linux and Windows only: on another system, the
// build stops here with the name below.
var _ = flapper_runs_on_macOS_Linux_and_Windows_only
