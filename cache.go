package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// A cache keeps the packages that a build downloaded, for the next machine with
// the same image. The package manager checks each file before it uses it.
type cache struct {
	m      machine
	dir    string // on this computer
	folder string // of the package manager, on the machine
}

func (m machine) cache(image, folder string) cache {
	return cache{m, filepath.Join(home(), "cache", filepath.Base(image)), folder}
}

// fill copies the packages to the machine. What is a month old is deleted first,
// because a newer version has often replaced it.
func (c cache) fill() error {
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}
	err := filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if i, err := d.Info(); err != nil || time.Since(i.ModTime()) < 30*24*time.Hour {
			return err
		}
		return os.Remove(path)
	})
	if err != nil {
		return err
	}
	return c.m.unpack([]string{"-C", c.dir, "."}, fmt.Sprintf("sudo mkdir -p %[1]s && sudo tar --no-same-owner -xf - -C %[1]s && touch /tmp/niwa-cache", c.folder))
}

// keep copies what the build downloaded back, and deletes the packages from the
// machine. The lists of packages stay there.
func (c cache) keep() error {
	tar := exec.Command("tar", "-xmf", "-", "-C", c.dir)
	tar.Stderr = os.Stderr
	in, err := tar.StdinPipe()
	if err != nil {
		return err
	}
	if err := tar.Start(); err != nil {
		return err
	}
	err = c.m.ssh(fmt.Sprintf(`sudo find %[1]s -type f -size +0 ! -path '*/partial/*' -cnewer /tmp/niwa-cache -printf '%%P\0' | sudo tar -C %[1]s --null -T - -cf - &&
sudo find %[1]s -type f '(' -name '*.rpm' -o -name '*.deb' ')' -delete`, c.folder), nil, in, os.Stderr)
	return errors.Join(err, in.Close(), tar.Wait())
}
