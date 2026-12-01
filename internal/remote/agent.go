package remote

import (
	"io"

	"golang.org/x/crypto/ssh/agent"
)

// newAgentClient returns the client for an SSH agent on this connection. It
// sends one request and waits for the reply before it does anything else.
//
// agent.NewClient only works like that for a connection without a Close
// method. For one that can be closed it starts a goroutine that reads the
// replies ahead of the requests, and the connections of Windows do not
// survive that. The named pipe of the OpenSSH agent, opened as a file, does
// one thing at a time: the sign request of a login is never written while
// that goroutine waits in its read, so the login hangs. And the exchange
// with Pageant has nothing to read until a request was written, which ends
// the client. So the Close method is hidden here; the caller closes the
// connection itself.
func newAgentClient(conn io.ReadWriter) agent.ExtendedAgent {
	return agent.NewClient(struct {
		io.Reader
		io.Writer
	}{conn, conn})
}
