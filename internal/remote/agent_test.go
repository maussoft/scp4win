package remote

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// testKeyring is an agent with one key, and that key.
func testKeyring(t *testing.T) (agent.Agent, ssh.PublicKey) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: priv, Comment: "test"}); err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatal(err)
	}
	return keyring, pub
}

// listThenSign uses an agent the way a login does: it asks for the keys,
// is busy with the server for a while and asks for a signature then, on the
// same connection. It fails when a request is not answered in time.
func listThenSign(t *testing.T, conn io.ReadWriter, pub ssh.PublicKey) {
	t.Helper()
	var signers []ssh.Signer
	step := func(what string, fn func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- fn() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s: %v", what, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the agent client hangs", what)
		}
	}
	client := newAgentClient(conn)
	step("list", func() (err error) {
		signers, err = client.Signers()
		if err == nil && (len(signers) != 1 || !bytes.Equal(signers[0].PublicKey().Marshal(), pub.Marshal())) {
			err = errors.New("not the key of the agent")
		}
		return err
	})
	// The key exchange with the server. A client that reads replies ahead
	// of its requests is waiting in a read by now.
	time.Sleep(200 * time.Millisecond)
	for range 2 { // ssh signs once per key it tries, on this connection
		step("sign", func() error {
			sig, err := signers[0].Sign(rand.Reader, []byte("data"))
			if err != nil {
				return err
			}
			return pub.Verify([]byte("data"), sig)
		})
		time.Sleep(50 * time.Millisecond)
	}
}

// oneAtATime is a connection that does one thing at a time, which is what
// a file handle of Windows does that was not opened for overlapped I/O: a
// write waits until the read that is in progress has returned. The named
// pipe of the OpenSSH agent is such a handle when it is opened as a file.
type oneAtATime struct {
	mu sync.Mutex
	net.Conn
}

func (c *oneAtATime) Read(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Conn.Read(b)
}

func (c *oneAtATime) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Conn.Write(b)
}

// TestAgentOnBlockingHandle is the hang of scp4win with an agent on the
// named pipe: the keys were listed, and the sign request of the login was
// never written because the client was waiting in a read on the same handle.
func TestAgentOnBlockingHandle(t *testing.T) {
	keyring, pub := testKeyring(t)
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		agent.ServeAgent(keyring, server)
		server.Close()
	}()
	listThenSign(t, &oneAtATime{Conn: client}, pub)
}

// exchange is a connection like the one to Pageant: a request that is
// written is answered at once, and there is nothing to read before a
// request was written.
type exchange struct {
	keyring  agent.Agent
	request  []byte
	response []byte
}

func (e *exchange) Write(b []byte) (int, error) {
	e.request = append(e.request, b...)
	if len(e.request) >= 4 && len(e.request) >= 4+int(binary.BigEndian.Uint32(e.request)) {
		var reply bytes.Buffer
		agent.ServeAgent(e.keyring, struct {
			io.Reader
			io.Writer
		}{bytes.NewReader(e.request), &reply})
		e.request = nil
		e.response = append(e.response, reply.Bytes()...)
	}
	return len(b), nil
}

func (e *exchange) Read(b []byte) (int, error) {
	if len(e.response) == 0 {
		return 0, io.EOF
	}
	n := copy(b, e.response)
	e.response = e.response[n:]
	return n, nil
}

func (e *exchange) Close() error { return nil }

// TestAgentOnRequestResponse is the same login with Pageant, where a read
// without a request finds nothing and ends the client.
func TestAgentOnRequestResponse(t *testing.T) {
	keyring, pub := testKeyring(t)
	listThenSign(t, &exchange{keyring: keyring}, pub)
}

// TestAgentOnSocket is the connection that never had the problem: a socket,
// as on Linux, reads and writes at the same time.
func TestAgentOnSocket(t *testing.T) {
	keyring, pub := testKeyring(t)
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		agent.ServeAgent(keyring, server)
		server.Close()
	}()
	listThenSign(t, client, pub)
}
