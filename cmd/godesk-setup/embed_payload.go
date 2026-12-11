//go:build windows && setuppayload

package main

import _ "embed"

//go:embed payload/GoDesk.exe
var embeddedGoDeskExe []byte
