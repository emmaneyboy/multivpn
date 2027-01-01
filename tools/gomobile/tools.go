//go:build tools

// Package tools pins the gomobile toolchain in a dedicated module. Importing
// the Android binding package keeps example.com/dnstt-go in this module's
// dependency graph for `gomobile bind` without adding gomobile's dependencies
// to the root client module.
package tools

import _ "example.com/dnstt-go/pkg/api"
