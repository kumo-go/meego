//go:build !viewpath && !moduleinit

package web

import (
	"os"
	"testing"
)

// TestMain initializes modules for the default web test process.
// Tests that must call AddViewPath run under -tags viewpath, and the
// Run guard test runs under -tags moduleinit. Those processes must
// not share this initialization.
func TestMain(m *testing.M) {
	InitMelonModule()
	if BConfig == nil {
		panic("TestMain: BConfig is nil after InitMelonModule")
	}
	os.Exit(m.Run())
}
