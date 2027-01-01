//go:build !darwin || !arm64

package main

import "errors"

var errNoMac = errors.New("only a Mac with Apple silicon can run macOS machines")

func signed() (string, error)              { return "", errNoMac }
func hostMac(_ machine, _, _ string) error { return errNoMac }
func installMac(_ machine, _ string) error { return errNoMac }
func newestMac() (string, error)           { return "", errNoMac }
func newIdentity(_ string) error           { return errNoMac }
