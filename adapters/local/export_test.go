package local

import (
	"net"
	"time"
)

// The door's deadlines, for the tests of package local_test.
const (
	ReadDeadline = readDeadline
	ReplyMargin  = replyMargin
)

// WithReplyLimit is w with n as the most bytes a reply that carries the close may have, for the tests
// that reach that bound without a queue long enough to reach MaxReply.
func WithReplyLimit(w Window, n int) Window {
	w.replyLimit = n
	return w
}

// CloseReply is the largest reply that carries the close receipt c.
func CloseReply(c []byte) []byte { return closeReply(c) }

// WithDial makes c connect to its socket with dial, for the tests that watch what a client reads from
// its connection.
func WithDial(c *Client, dial func(network, address string, timeout time.Duration) (net.Conn, error)) {
	c.dial = dial
}
