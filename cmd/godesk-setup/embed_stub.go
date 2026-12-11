//go:build !windows || !setuppayload

package main

// Placeholder when built without -tags setuppayload (e.g., during go test ./...).
var embeddedGoDeskExe []byte
