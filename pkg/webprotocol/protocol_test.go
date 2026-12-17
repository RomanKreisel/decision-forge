package webprotocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

func encodedEvent(t *testing.T, event any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewWriter(&buf).Write(event); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return buf.String()
}

func TestEventsEncodeExactCompactJSON(t *testing.T) {
	tests := []struct {
		name  string
		event any
		want  string
	}{
		{
			name: "ready",
			event: Ready{
				Type:     EventReady,
				Version:  Version,
				Port:     54321,
				URL:      "http://127.0.0.1:54321",
				Docs:     "http://127.0.0.1:54321/docs",
				Token:    "initial",
				Link:     "http://127.0.0.1:54321/#bootstrap=initial",
				Sessions: 0,
			},
			want: `{"t":"ready","v":1,"port":54321,"url":"http://127.0.0.1:54321","docs":"http://127.0.0.1:54321/docs","token":"initial","link":"http://127.0.0.1:54321/#bootstrap=initial","sessions":0}` + "\n",
		},
		{
			name: "token minted",
			event: TokenMinted{
				Type:     EventTokenMinted,
				Token:    "fresh",
				Link:     "http://127.0.0.1:54321/#bootstrap=fresh",
				Sessions: 0,
			},
			want: `{"t":"token.minted","token":"fresh","link":"http://127.0.0.1:54321/#bootstrap=fresh","sessions":0}` + "\n",
		},
		{
			name: "token consumed",
			event: TokenConsumed{
				Type:     EventTokenConsumed,
				Token:    "replacement",
				Link:     "http://127.0.0.1:54321/#bootstrap=replacement",
				Sessions: 1,
			},
			want: `{"t":"token.consumed","token":"replacement","link":"http://127.0.0.1:54321/#bootstrap=replacement","sessions":1}` + "\n",
		},
		{
			name:  "shutdown",
			event: Shutdown{Type: EventShutdown, Reason: "Q"},
			want:  `{"t":"shutdown","reason":"Q"}` + "\n",
		},
		{
			name:  "exit",
			event: Exit{Type: EventExit, Code: 0},
			want:  `{"t":"exit","code":0}` + "\n",
		},
		{
			name:  "log",
			event: Log{Type: EventLog, Level: LevelWarn, Message: "bad command"},
			want:  `{"t":"log","lvl":"warn","msg":"bad command"}` + "\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := encodedEvent(t, test.event); got != test.want {
				t.Errorf("encoded event mismatch:\n got: %s\nwant: %s", got, test.want)
			}
		})
	}
}

func TestCommandJSONEncodesOpenWithoutReason(t *testing.T) {
	got := commandJSON(t, Command{Type: CommandOpen})
	if got != `{"t":"open"}` {
		t.Errorf("open command = %s, want compact {\"t\":\"open\"}", got)
	}

	got = commandJSON(t, Command{Type: CommandShutdown, Reason: "launcher"})
	if got != `{"t":"shutdown","reason":"launcher"}` {
		t.Errorf("shutdown command = %s", got)
	}
}

func commandJSON(t *testing.T, cmd Command) string {
	t.Helper()
	data, err := json.Marshal(cmd)
	if err != nil {
		t.Fatalf("marshal command: %v", err)
	}
	return string(data)
}

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		want    Command
		wantErr error
	}{
		{name: "open", line: `{"t":"open"}`, want: Command{Type: CommandOpen}},
		{name: "open with CRLF", line: "{\"t\":\"open\"}\r\n", want: Command{Type: CommandOpen}},
		{name: "open with surrounding spaces", line: `  {"t":"open"}  `, want: Command{Type: CommandOpen}},
		{
			name: "shutdown with reason",
			line: `{"t":"shutdown","reason":"launcher"}`,
			want: Command{Type: CommandShutdown, Reason: "launcher"},
		},
		{
			name: "shutdown defaults to empty reason",
			line: `{"t":"shutdown"}`,
			want: Command{Type: CommandShutdown},
		},
		{name: "empty", line: "", wantErr: ErrEmptyCommand},
		{name: "whitespace", line: " \t\r\n", wantErr: ErrEmptyCommand},
		{name: "malformed JSON", line: `not json`, wantErr: errors.New("invalid command JSON")},
		{name: "duplicate type", line: `{"t":"open","t":"shutdown"}`, wantErr: errors.New("invalid command JSON")},
		{name: "missing type", line: `{"reason":"x"}`, wantErr: errors.New("missing command type")},
		{name: "unknown type", line: `{"t":"nope"}`, wantErr: ErrUnknownCommand},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseCommand([]byte(test.line))
			if test.wantErr != nil {
				if err == nil {
					t.Fatalf("ParseCommand(%q) = %+v, want error", test.line, got)
				}
				if errors.Is(test.wantErr, ErrUnknownCommand) {
					if !errors.Is(err, ErrUnknownCommand) {
						t.Errorf("error %v does not wrap ErrUnknownCommand", err)
					}
				} else if !strings.Contains(err.Error(), test.wantErr.Error()) {
					t.Errorf("error %v does not contain %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCommand(%q): %v", test.line, err)
			}
			if got != test.want {
				t.Errorf("ParseCommand(%q) = %+v, want %+v", test.line, got, test.want)
			}
		})
	}
}

func TestWriterConcurrentWritesDoNotInterleave(t *testing.T) {
	var buf bytes.Buffer
	writer := NewWriter(&buf)

	const goroutines = 16
	const perGoroutine = 50

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				if err := writer.Write(Log{
					Type:    EventLog,
					Level:   LevelInfo,
					Message: strings.Repeat("x", 64),
				}); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	scanner := bufio.NewScanner(strings.NewReader(buf.String()))
	lines := 0
	for scanner.Scan() {
		lines++
		var event struct {
			Type string `json:"t"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatalf("line %d is not valid JSON: %v (%q)", lines, err, scanner.Text())
		}
		if event.Type != EventLog {
			t.Errorf("line %d type = %q, want %q", lines, event.Type, EventLog)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if want := goroutines * perGoroutine; lines != want {
		t.Errorf("wrote %d lines, want %d", lines, want)
	}
}

func TestWriterWithoutSinkReturnsClosedPipe(t *testing.T) {
	writer := NewWriter(nil)
	if err := writer.Write(Exit{Type: EventExit, Code: 0}); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("Write to nil sink = %v, want a closed-pipe error", err)
	}
}
