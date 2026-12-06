package protocol

import "context"

import "github.com/zombocoder/go-freebsd-relay/internal/wire"

// Result is relayd's answer to a command.
type Result int

// Command results.
const (
	ResultOK Result = iota
	ResultFail
)

// Command sends a request that relayd answers with IMSG_CTL_OK or
// IMSG_CTL_FAIL.
func (c *Conn) Command(ctx context.Context, typ uint32, payload []byte) (Result, error) {
	if err := c.send(ctx, typ, payload); err != nil {
		return 0, err
	}
	m, err := c.recvReply(ctx)
	if err != nil {
		return 0, err
	}
	switch m.Type {
	case wire.CtlOK:
		return ResultOK, nil
	case wire.CtlFail:
		return ResultFail, nil
	}
	return 0, c.unexpected(m, "command")
}

// Notify sends a request relayd does not answer (reload, load, verbose).
// Success means the request was written.
func (c *Conn) Notify(ctx context.Context, typ uint32, payload []byte) error {
	return c.send(ctx, typ, payload)
}
