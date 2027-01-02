//go:build linux && amd64

// A producer-only entrypoint for the physical confinement test image.
// Docker's existing default restrictions remain in effect. The launcher
// adds a one-way socket denial in its own process before running one fixed
// test binary; it cannot configure the host, change the container, or run
// arbitrary commands.
package main

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, "producer confinement refused:", err)
	os.Exit(2)
}

func main() {
	if len(os.Args) != 1 {
		fail(fmt.Errorf("unexpected launcher arguments"))
	}
	runtime.LockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		fail(err)
	}
	// seccomp_data.nr is at offset zero; arch is at offset four. The
	// architecture and call inventory match the existing Linux amd64
	// confinement scope. Any other architecture is refused.
	const (
		loadWord = 0x20
		jumpEqual = 0x15
		returnK = 0x06
		archAMD64 = 0xc000003e
		kill = 0x80000000
		allow = 0x7fff0000
		deny = 0x00050000 | uint32(unix.EPERM)
	)
	filter := []unix.SockFilter{
		{Code: loadWord, K: 4},
		{Code: jumpEqual, Jt: 1, K: archAMD64},
		{Code: returnK, K: kill},
		{Code: loadWord, K: 0},
	}
	for _, call := range []uint32{
		unix.SYS_SOCKET, unix.SYS_CONNECT, unix.SYS_ACCEPT,
		unix.SYS_SENDTO, unix.SYS_RECVFROM, unix.SYS_SENDMSG,
		unix.SYS_RECVMSG, unix.SYS_SHUTDOWN, unix.SYS_BIND,
		unix.SYS_LISTEN, unix.SYS_GETSOCKNAME, unix.SYS_GETPEERNAME,
		unix.SYS_SOCKETPAIR, unix.SYS_SETSOCKOPT, unix.SYS_GETSOCKOPT,
		unix.SYS_ACCEPT4, unix.SYS_RECVMMSG, unix.SYS_SENDMMSG,
	} {
		filter = append(filter, unix.SockFilter{Code: jumpEqual, Jf: 1, K: call},
			unix.SockFilter{Code: returnK, K: deny})
	}
	filter = append(filter, unix.SockFilter{Code: returnK, K: allow})
	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	err := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER,
		uintptr(unsafe.Pointer(&program)), 0, 0)
	runtime.KeepAlive(filter)
	if err != nil {
		fail(err)
	}
	// Exec replaces the locked caller and inherits its additional filter.
	// There is no process launched before filter installation succeeds.
	const tests = "/proof-tests"
	err = unix.Exec(tests, []string{
		tests, "-test.v", "-test.count=1", "-test.timeout=60s",
		"-test.run=^(TestNativeConsumerCleanRuntimeBoundary|TestStandaloneDirectoryProofWithoutExternalTools|TestOrdinaryDirectoryReaderRefusesUnsafePaths|TestDirectoryProofWithQuotedKitPath)$",
	}, []string{"PATH=/empty", "HOME=/tmp", "TMPDIR=/tmp", "TZ=UTC"})
	fail(err)
}
