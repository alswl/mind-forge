package upgrade

import (
	"encoding/binary"
	"fmt"
	"os"
	"reflect"
	"syscall"
	"unsafe"
)

func runningImage() (string, fileIdentity, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fileIdentity{}, err
	}
	address := reflect.ValueOf(runningImage).Pointer()
	// proc_regionwithpathinfo in the Darwin SDK, shared by arm64 and amd64.
	var region [1272]byte
	const regionPathInfo = 8
	n, _, errno := callProcInfo(procPIDInfoAddress, uintptr(os.Getpid()), regionPathInfo, address,
		uintptr(unsafe.Pointer(&region[0])), uintptr(len(region)), 0)
	if errno != 0 {
		return "", fileIdentity{}, fmt.Errorf("examining executable mapping: %w", errno)
	}
	start := binary.NativeEndian.Uint64(region[80:88])
	size := binary.NativeEndian.Uint64(region[88:96])
	id := fileIdentity{uint64(binary.NativeEndian.Uint32(region[96:100])), binary.NativeEndian.Uint64(region[104:112])}
	if n != uintptr(len(region)) || uint64(address) < start || uint64(address)-start >= size || id.Inode == 0 {
		return "", fileIdentity{}, fmt.Errorf("cannot identify the executable mapping")
	}
	return path, id, nil
}

// Use the runtime's Darwin libc bridge so release builds still disable CGO.
// The same bridge is used by golang.org/x/sys/unix on Darwin.
//
//go:linkname callProcInfo syscall.syscall6
//go:uintptrescapes
func callProcInfo(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, errno syscall.Errno)

var procPIDInfoAddress uintptr

//go:cgo_import_dynamic libc_proc_pidinfo proc_pidinfo "/usr/lib/libSystem.B.dylib"
