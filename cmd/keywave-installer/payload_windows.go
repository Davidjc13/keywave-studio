//go:build windows && installer

package main

import _ "embed"

//go:embed payload/keywave-studio.exe
var embeddedStudioExe []byte
