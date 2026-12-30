package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

func ownSize(_ string, i fs.FileInfo) int64 { return blocks(i) }

// hostMemory is how many bytes of memory this computer has.
func hostMemory() (uint64, error) {
	var i syscall.Sysinfo_t
	err := syscall.Sysinfo(&i)
	return uint64(i.Totalram) * uint64(i.Unit), err
}

// shareSpace has cp make a file that takes space only for what changes later, on a
// file system that can.
const shareSpace = "--reflink=auto"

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
