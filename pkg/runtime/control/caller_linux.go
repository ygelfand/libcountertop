package control

import (
	"net"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// powerless is a root program that gave up root's powers, as the cast engine has.
func powerless(uid, pid int) bool {
	if uid != 0 {
		return false
	}
	status, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return true
	}
	return strings.Contains(string(status), "\nCapBnd:\t0000000000000000\n")
}

func Caller(conn net.Conn) (int, bool) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return -1, false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return -1, false
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil || credErr != nil || cred == nil {
		return -1, false
	}
	uid := int(cred.Uid)
	return uid, (uid == 0 || uid == 2000 || uid == os.Getuid()) && !powerless(uid, int(cred.Pid))
}
