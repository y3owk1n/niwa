package main

import (
	"io"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

const relayPort = 22

// join copies both ways until one side ends.
func join(a, b io.ReadWriter) {
	done := make(chan struct{}, 2)
	one := func(to io.Writer, from io.Reader) {
		_, _ = io.Copy(to, from)
		done <- struct{}{}
	}
	go one(a, b)
	go one(b, a)
	<-done
}

// relayMac runs in a macOS machine. It hands the connections from the process that owns the
// machine on to the SSH server.
func relayMac() error {
	s, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM, 0)
	if err != nil {
		return err
	}
	if err := unix.Bind(s, &unix.SockaddrVM{CID: unix.VMADDR_CID_ANY, Port: relayPort}); err != nil {
		return err
	}
	if err := unix.Listen(s, 16); err != nil {
		return err
	}
	for {
		c, _, err := unix.Accept(s)
		if err != nil {
			return err
		}
		go func() {
			outside := os.NewFile(uintptr(c), "relay")
			defer outside.Close()
			ssh, err := net.Dial("tcp", "127.0.0.1:22")
			if err != nil {
				return
			}
			defer ssh.Close()
			join(ssh, outside)
		}()
	}
}
