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
	Address          string
	Timeout          time.Duration
	MaxSignatureAge  time.Duration
	now              func() time.Time
}

func (s ClamAVScanner) Scan(ctx context.Context, source io.Reader) (bool, error) {
	if strings.TrimSpace(s.Address) == "" {
		return false, errors.New("ClamAV address is not configured")
	}
	if err := s.checkSignatureFreshness(ctx); err != nil {
		return false, fmt.Errorf("ClamAV signature freshness check failed: %w", err)
	}
	connection, err := s.dial(ctx)
	if err != nil {
		return false, fmt.Errorf("connect to ClamAV for evidence scan: %w", err)
	}
	defer connection.Close()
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
	response, err := readClamAVResponse(connection)
	if err != nil {
		return false, fmt.Errorf("read ClamAV scan result: %w", err)
	}
	switch {
	case strings.HasSuffix(response, " OK"):
		return true, nil
	case strings.Contains(response, " FOUND"):
		return false, nil
	default:
		return false, errors.New("ClamAV returned an indeterminate scan result")
	}
}

// checkSignatureFreshness requires clamd to confirm that its loaded database
// is current and that the database build timestamp is within the configured age.
// Both commands are fail-closed: disabled, malformed, stale, or unreachable
// signature information leaves the evidence pending and unavailable.
func (s ClamAVScanner) checkSignatureFreshness(ctx context.Context) error {
	selfCheck, err := s.command(ctx, "SELFCHECK")
	if err != nil {
		return fmt.Errorf("ClamAV SELFCHECK unavailable: %w", err)
	}
	normalised := strings.ToLower(strings.TrimSpace(selfCheck))
	if !strings.Contains(normalised, "database status ok") && normalised != "ok" {
		return errors.New("ClamAV self-check did not confirm current database status")
	}

	version, err := s.command(ctx, "VERSION")
	if err != nil {
		return fmt.Errorf("ClamAV VERSION unavailable: %w", err)
	}
	builtAt, err := parseClamAVDatabaseBuildTime(version)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if s.now != nil {
		now = s.now().UTC()
	}
	if builtAt.After(now.Add(5 * time.Minute)) {
		return errors.New("ClamAV database build timestamp is in the future")
	}
	maxAge := s.MaxSignatureAge
	if maxAge <= 0 {
		maxAge = 48 * time.Hour
	}
	if now.Sub(builtAt) > maxAge {
		return fmt.Errorf("ClamAV signature database is older than the configured maximum age of %s", maxAge)
	}
	return nil
}

func parseClamAVDatabaseBuildTime(response string) (time.Time, error) {
	response = strings.TrimSpace(strings.TrimSuffix(response, "\x00"))
	parts := strings.Split(response, "/")
	if len(parts) < 3 {
		return time.Time{}, errors.New("ClamAV VERSION response does not contain a database build timestamp")
	}
	value := strings.TrimSpace(parts[len(parts)-1])
	for _, layout := range []string{
		"Mon Jan _2 15:04:05 2006",
		"Mon Jan 2 15:04:05 2006",
	} {
		if builtAt, err := time.Parse(layout, value); err == nil {
			return builtAt.UTC(), nil
		}
	}
	return time.Time{}, errors.New("ClamAV VERSION database build timestamp is invalid")
}

func (s ClamAVScanner) command(ctx context.Context, command string) (string, error) {
	connection, err := s.dial(ctx)
	if err != nil {
		return "", err
	}
	defer connection.Close()
	if err := writeAll(connection, []byte("z"+command+"\x00")); err != nil {
		return "", err
	}
	return readClamAVResponse(connection)
}

func (s ClamAVScanner) dial(ctx context.Context) (net.Conn, error) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	dialer := net.Dialer{Timeout: timeout}
	connection, err := dialer.DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("set ClamAV deadline: %w", err)
	}
	return connection, nil
}

func readClamAVResponse(connection net.Conn) (string, error) {
	response, err := bufio.NewReader(io.LimitReader(connection, 4096)).ReadString(0)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimSuffix(response, "\x00")), nil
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
