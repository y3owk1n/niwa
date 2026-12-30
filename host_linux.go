package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"syscall"
)

func ownSize(_ string, i fs.FileInfo) int64 { return blocks(i) }

// hostMemory is how many bytes of memory this computer has.
func hostMemory() (uint64, error) {
	var i syscall.Sysinfo_t
	err := syscall.Sysinfo(&i)
	return uint64(i.Totalram) * uint64(i.Unit), err
}

var (
	processorName  = regexp.MustCompile(`(?m)^(?:model name|CPU part)\s*: (.*)$`)
	processorFlags = regexp.MustCompile(`(?m)^(?:flags|Features)\s*: (.*)$`)
)

// processor names the kind of processor, and a sum of what it can do. In the cloud,
// two of one name can differ.
func processor() string {
	b, _ := os.ReadFile("/proc/cpuinfo")
	name, flags := processorName.FindSubmatch(b), processorFlags.FindSubmatch(b)
	if name == nil || flags == nil {
		return ""
	}
	return fmt.Sprintf("%s %.8x", name[1], sha256.Sum256(flags[1]))
}

// shareSpace has cp make a file that takes space only for what changes later, on a
// file system that can.
const shareSpace = "--reflink=auto"

// onlyShared also fails on every other file system.
const onlyShared = "--reflink=always"

// hostReady says what keeps this computer from running a machine. Without KVM, Lima
// would run it many times slower.
func hostReady() error {
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("this computer has no /dev/kvm, turn on virtualization in its firmware, or nested virtualization when it is a virtual machine itself")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("you cannot use /dev/kvm, run: sudo usermod -aG kvm $USER, then log in again")
	case err != nil:
		return err
	}
	return f.Close()
}

// openScreen shows a VNC address in the app that the desktop has for it. Many have
// none, so it prints the address for another one.
func openScreen(address, password string) error {
	fmt.Printf("%s  password %s\n", address, password)
	open, err := exec.LookPath("xdg-open")
	if err != nil {
		return nil
	}
	_ = exec.Command(open, "vnc://:"+password+"@"+address).Run()
	return nil
}
