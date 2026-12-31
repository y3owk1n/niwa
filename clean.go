package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// clean deletes what the machines do not need to run, and the copies that niwa made by
// itself. The other machines and their saved states stay as they are.
func clean() error {
	if err := os.MkdirAll(home(), 0o755); err != nil { // to ask how full its disk is
		return err
	}
	unlock, err := lockAll() // a build reads some of these files
	defer unlock()
	if err != nil {
		return err
	}
	downloads, err := limaDownloads()
	if err != nil {
		return err
	}
	// Lima copies the Windows installer and its drivers. After the install, which
	// this file ends, it only reads the label at the start of the disc.
	var installers []string
	done, err := filepath.Glob(filepath.Join(home(), "lima", "*", "win-done-installation"))
	if err != nil {
		return err
	}
	for _, d := range done {
		installers = append(installers, filepath.Join(filepath.Dir(d), "iso"), filepath.Join(filepath.Dir(d), "virtio-win"))
	}
	copies, err := filepath.Glob(filepath.Join(home(), "lima", "*", "niwa-owner"))
	if err != nil {
		return err
	}
	unused := func(path string) error {
		if m := machine(filepath.Base(filepath.Dir(path))); !m.running() {
			return m.delete()
		}
		return nil
	}
	return errors.Join(
		free("copies that niwa made for a project", unused, copies...),
		free("packages that builds downloaded", os.RemoveAll, filepath.Join(home(), "cache")),
		free("images that Lima downloaded", os.RemoveAll, downloads),
		free("copies of the Windows installer", shorten, installers...),
		free("screenshots without a name of yours", os.RemoveAll, filepath.Join(home(), "shots")),
		free("evidence of failed checks", os.RemoveAll, filepath.Join(home(), "failed")),
	)
}

// lockAll keeps other niwa processes off every machine that has ever been locked. An error
// also has an unlock, for those that it got.
func lockAll() (unlock func(), err error) {
	var all []func()
	unlock = func() {
		for _, u := range all {
			u()
		}
	}
	locks, err := os.ReadDir(filepath.Join(home(), "locks"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return unlock, err
	}
	for _, l := range locks {
		one, err := machine(l.Name()).tryLock()
		if errors.Is(err, errBusy) {
			return unlock, fmt.Errorf("another niwa uses %s, clean up when it is done", l.Name())
		}
		if err != nil {
			return unlock, err
		}
		all = append(all, one)
	}
	return unlock, nil
}

// free drops the paths, and prints how much space that gave. The size of a file says little
// here, because on a Mac copies can share their space.
func free(what string, drop func(string) error, paths ...string) error {
	before, err := freeSpace()
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := drop(p); err != nil {
			return err
		}
	}
	after, err := freeSpace()
	if err != nil {
		return err
	}
	fmt.Printf("%6.1f GB  %s\n", float64(max(0, after-before))/1e9, what)
	return nil
}

// freeSpace is the number of bytes that are free on the disk with the machines.
func freeSpace() (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(home(), &s); err != nil {
		return 0, fmt.Errorf("read the free space of %s: %w", home(), err)
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

// shorten keeps the first MB of a file.
func shorten(path string) error {
	i, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || i.Size() <= 1<<20 {
		return err
	}
	return os.Truncate(path, 1<<20)
}

// diskUse adds up the space that deleting a folder would free.
func diskUse(dir string) (bytes int64) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // a file that just went away
		}
		if i, err := d.Info(); err == nil && i.Mode().IsRegular() {
			bytes += ownSize(path, i)
		}
		return nil
	})
	return bytes
}

// blocks is the space that a file takes, together with what it shares.
func blocks(i fs.FileInfo) int64 {
	if s, ok := i.Sys().(*syscall.Stat_t); ok {
		return s.Blocks * 512
	}
	return 0
}
