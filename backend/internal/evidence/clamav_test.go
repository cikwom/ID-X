package evidence

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestClamAVScannerStreamsAndInterpretsResults(t *testing.T) {
	for _, tc := range []struct {
		name string
		response string
		wantClean bool
	}{
		{name: "clean", response: "stream: OK\x00", wantClean: true},
		{name: "infected", response: "stream: Eicar-Test-Signature FOUND\x00", wantClean: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil { t.Fatal(err) }
			defer listener.Close()
			go func() {
				connection, acceptErr := listener.Accept()
				if acceptErr != nil { return }
				defer connection.Close()
				reader := bufio.NewReader(connection)
				command, _ := reader.ReadString(0)
				if command != "zINSTREAM\x00" { return }
				for {
					var size [4]byte
					if _, err := io.ReadFull(reader, size[:]); err != nil { return }
					length := binary.BigEndian.Uint32(size[:])
					if length == 0 { break }
					if _, err := io.CopyN(io.Discard, reader, int64(length)); err != nil { return }
				}
				_, _ = io.WriteString(connection, tc.response)
			}()
			scanner := ClamAVScanner{Address: listener.Addr().String(), Timeout: time.Second}
			clean, err := scanner.Scan(context.Background(), strings.NewReader("safe test evidence bytes"))
			if err != nil { t.Fatal(err) }
			if clean != tc.wantClean { t.Fatalf("clean = %v, want %v", clean, tc.wantClean) }
		})
	}
}

func TestClamAVScannerFailsClosedWhenUnavailableOrUnconfigured(t *testing.T) {
	scanner := ClamAVScanner{}
	if clean, err := scanner.Scan(context.Background(), strings.NewReader("data")); err == nil || clean {
		t.Fatal("unconfigured scanner must fail closed")
	}
	scanner = ClamAVScanner{Address: "127.0.0.1:1", Timeout: 100 * time.Millisecond}
	if clean, err := scanner.Scan(context.Background(), strings.NewReader("data")); err == nil || clean {
		t.Fatal(fmt.Sprintf("unavailable scanner must fail closed, clean=%v err=%v", clean, err))
	}
}
