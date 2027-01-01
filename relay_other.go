//go:build !darwin

package main

func relayMac() error { return errNoMac }
