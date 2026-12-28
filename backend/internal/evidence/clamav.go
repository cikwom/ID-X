package evidence

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

type Scanner interface {
	Scan(context.Context, io.Reader) (clean bool, err error)
}

type ClamAVScanner struct {
	Address string
	Timeout time.Duration
}

func (s ClamAVScanner) Scan(ctx context.Context, source io.Reader) (bool, error) {
	if strings.TrimSpace(s.Address) == "" {
		return false, errors.New("ClamAV address is not configured")
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	dialer := net.Dialer{Timeout: timeout}
	connection, err := dialer.DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return false, fmt.Errorf("connect to ClamAV: %w", err)
	}
	defer connection.Close()
	deadline := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return false, fmt.Errorf("set ClamAV deadline: %w", err)
	}
	if err := writeAll(connection, []byte("zINSTREAM\x00")); err != nil {
		return false, fmt.Errorf("start ClamAV stream: %w", err)
	}
	buffer := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, readErr := source.Read(buffer)
		if n > 0 {
			var length [4]byte
			binary.BigEndian.PutUint32(length[:], uint32(n))
			if err := writeAll(connection, length[:]); err != nil {
				return false, fmt.Errorf("send ClamAV chunk length: %w", err)
			}
			if err := writeAll(connection, buffer[:n]); err != nil {
				return false, fmt.Errorf("send ClamAV chunk: %w", err)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return false, fmt.Errorf("read evidence for ClamAV: %w", readErr)
		}
		if n == 0 {
			return false, io.ErrNoProgress
		}
	}
	if err := writeAll(connection, []byte{0, 0, 0, 0}); err != nil {
		return false, fmt.Errorf("finish ClamAV stream: %w", err)
	}
	response, err := bufio.NewReader(io.LimitReader(connection, 4096)).ReadString(0)
	if err != nil {
		return false, fmt.Errorf("read ClamAV result: %w", err)
	}
	response = strings.TrimSpace(strings.TrimSuffix(response, "\x00"))
	switch {
	case strings.HasSuffix(response, " OK"):
		return true, nil
	case strings.Contains(response, " FOUND"):
		return false, nil
	default:
		return false, fmt.Errorf("ClamAV returned an indeterminate result")
	}
}


func writeAll(destination io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := destination.Write(data)
		if n > 0 {
			data = data[n:]
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}
