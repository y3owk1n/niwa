package main

import (
	"encoding/binary"
	"io/fs"
	"syscall"
	"unsafe"
)

// ownSize is the space that deleting a file would free. A copy can share the
// rest with its original, as Lima's copy of the Windows installer does.
func ownSize(path string, i fs.FileInfo) int64 {
	// See ATTR_CMNEXT_PRIVATESIZE in man getattrlist.
	list := struct {
		count, _                      uint16
		common, volume, dir, file, ex uint32
	}{count: 5, ex: 0x8}
	var answer [12]byte // its own length, then the size
	name, err := syscall.BytePtrFromString(path)
	if err != nil {
		return blocks(i)
	}
	const noFollow, extended = 0x1, 0x20
	_, _, failed := syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&list)),
		uintptr(unsafe.Pointer(&answer)), unsafe.Sizeof(answer), noFollow|extended, 0)
	if failed != 0 || binary.NativeEndian.Uint32(answer[:]) != uint32(len(answer)) {
		return blocks(i) // not a disk where files share space
	}
	return int64(binary.NativeEndian.Uint64(answer[4:]))
}
