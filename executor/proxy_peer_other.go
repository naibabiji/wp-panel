//go:build !linux

package executor

import (
	"errors"
	"net"
)

func registrationUID(c *net.UnixConn) (uint32, error) {
	return 0, errors.New("registration requires Linux")
}
