//go:build !darwin

package main

import "io/fs"

func ownSize(_ string, i fs.FileInfo) int64 { return blocks(i) }
