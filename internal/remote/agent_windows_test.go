//go:build windows

package remote

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/sys/windows"
)

// TestAgentOnNamedPipe is the login of TestAgentOnBlockingHandle on the real
// thing: an agent on a named pipe, reached the way scp4win reaches the
// OpenSSH agent. It needs Windows to mean something; Wine lets a file handle
// read and write at the same time.
func TestAgentOnNamedPipe(t *testing.T) {
	keyring, pub := testKeyring(t)
	name := fmt.Sprintf(`\\.\pipe\scp4win-test-%d`, os.Getpid())
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateNamedPipe(p, windows.PIPE_ACCESS_DUPLEX,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		// The agent reads a request and writes the reply, never both at
		// once, so it can use its end of the pipe as a file too.
		if err := windows.ConnectNamedPipe(h, nil); err != nil && err != windows.ERROR_PIPE_CONNECTED {
			windows.CloseHandle(h)
			return
		}
		f := os.NewFile(uintptr(h), name)
		agent.ServeAgent(keyring, f)
		f.Close()
	}()

	t.Setenv("SSH_AUTH_SOCK", name)
	conn, err := dialAgent()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	listThenSign(t, conn, pub)
}
