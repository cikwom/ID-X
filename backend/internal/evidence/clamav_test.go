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

func startClamAVProtocolTestServer(t *testing.T, selfCheck, version, scanResponse string) (string, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	commands := make(chan string, 4)
	go func() {
		for {
			connection, acceptErr := listener.Accept()
			if acceptErr != nil { return }
			reader := bufio.NewReader(connection)
			command, readErr := reader.ReadString(0)
			if readErr != nil { _ = connection.Close(); continue }
			commands <- command
			switch command {
			case "zSELFCHECK\x00":
				_, _ = io.WriteString(connection, selfCheck)
			case "zVERSION\x00":
				_, _ = io.WriteString(connection, version)
			case "zINSTREAM\x00":
				for {
					var size [4]byte
					if _, err := io.ReadFull(reader, size[:]); err != nil { _ = connection.Close(); return }
					length := binary.BigEndian.Uint32(size[:])
					if length == 0 { break }
					if _, err := io.CopyN(io.Discard, reader, int64(length)); err != nil { _ = connection.Close(); return }
				}
				_, _ = io.WriteString(connection, scanResponse)
				_ = connection.Close()
				return
			default:
				_, _ = io.WriteString(connection, "COMMAND UNAVAILABLE\x00")
			}
			_ = connection.Close()
		}
	}()
	t.Cleanup(func() { _ = listener.Close() })
	return listener.Addr().String(), commands
}

func clamAVVersionResponse(builtAt time.Time) string {
	return "ClamAV 1.5.5/28123/" + builtAt.UTC().Format("Mon Jan _2 15:04:05 2006") + "\x00"
}

func TestClamAVScannerStreamsOnlyAfterFreshnessChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		scanResponse string
		wantClean bool
	}{
		{name:"clean", scanResponse:"stream: OK\x00", wantClean:true},
		{name:"infected", scanResponse:"stream: Eicar-Test-Signature FOUND\x00", wantClean:false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
			address, commands := startClamAVProtocolTestServer(t,
				"SelfCheck: Database status OK.\x00",
				clamAVVersionResponse(now.Add(-2*time.Hour)),
				tc.scanResponse,
			)
			scanner := ClamAVScanner{
				Address: address, Timeout: time.Second, MaxSignatureAge: 48*time.Hour,
				now: func() time.Time { return now },
			}
			clean, err := scanner.Scan(context.Background(), strings.NewReader("safe test evidence bytes"))
			if err != nil { t.Fatal(err) }
			if clean != tc.wantClean { t.Fatalf("clean = %v, want %v", clean, tc.wantClean) }
			for _, expected := range []string{"zSELFCHECK\x00", "zVERSION\x00", "zINSTREAM\x00"} {
				if command := <-commands; command != expected {
					t.Fatalf("ClamAV command = %q, want %q", command, expected)
				}
			}
		})
	}
}

func TestClamAVScannerRejectsStaleOrUnverifiableSignatureDatabases(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		selfCheck string
		version string
		wantCommands []string
	}{
		{name:"self check unavailable", selfCheck:"COMMAND UNAVAILABLE\x00", version:clamAVVersionResponse(now), wantCommands:[]string{"zSELFCHECK\x00"}},
		{name:"database check not current", selfCheck:"SelfCheck: Database modification detected. Forcing reload.\x00", version:clamAVVersionResponse(now), wantCommands:[]string{"zSELFCHECK\x00"}},
		{name:"stale database", selfCheck:"SelfCheck: Database status OK.\x00", version:clamAVVersionResponse(now.Add(-72*time.Hour)), wantCommands:[]string{"zSELFCHECK\x00","zVERSION\x00"}},
		{name:"malformed version", selfCheck:"SelfCheck: Database status OK.\x00", version:"ClamAV 1.5.5/28123/no-date\x00", wantCommands:[]string{"zSELFCHECK\x00","zVERSION\x00"}},
		{name:"future database timestamp", selfCheck:"SelfCheck: Database status OK.\x00", version:clamAVVersionResponse(now.Add(24*time.Hour)), wantCommands:[]string{"zSELFCHECK\x00","zVERSION\x00"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			address, commands := startClamAVProtocolTestServer(t, tc.selfCheck, tc.version, "stream: OK\x00")
			scanner := ClamAVScanner{
				Address: address, Timeout: time.Second, MaxSignatureAge: 48*time.Hour,
				now: func() time.Time { return now },
			}
			if clean, err := scanner.Scan(context.Background(), strings.NewReader("must not scan")); err == nil || clean {
				t.Fatalf("stale/unverifiable scanner must fail closed, clean=%v err=%v", clean, err)
			}
			for _, expected := range tc.wantCommands {
				if command := <-commands; command != expected {
					t.Fatalf("ClamAV command = %q, want %q", command, expected)
				}
			}
			select {
			case command := <-commands:
				if command == "zINSTREAM\x00" { t.Fatal("evidence must not be streamed when freshness cannot be confirmed") }
			default:
			}
		})
	}
}

func TestParseClamAVDatabaseBuildTime(t *testing.T) {
	expected := time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC)
	parsed, err := parseClamAVDatabaseBuildTime(clamAVVersionResponse(expected))
	if err != nil { t.Fatal(err) }
	if !parsed.Equal(expected) { t.Fatalf("parsed time = %s, want %s", parsed, expected) }
	if _, err := parseClamAVDatabaseBuildTime("COMMAND UNAVAILABLE\x00"); err == nil {
		t.Fatal("missing database timestamp must be rejected")
	}
}

func TestClamAVScannerFailsClosedWhenUnavailableOrUnconfigured(t *testing.T) {
	scanner := ClamAVScanner{}
	if clean, err := scanner.Scan(context.Background(), strings.NewReader("data")); err == nil || clean {
		t.Fatal("unconfigured scanner must fail closed")
	}
	scanner = ClamAVScanner{Address: "127.0.0.1:1", Timeout: 100*time.Millisecond}
	if clean, err := scanner.Scan(context.Background(), strings.NewReader("data")); err == nil || clean {
		t.Fatal(fmt.Sprintf("unavailable scanner must fail closed, clean=%v err=%v", clean, err))
	}
}
