package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// setup runs Setup with the given env vars, capturing the output.
func setup(t *testing.T, format, level string) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	t.Setenv("LOG_FORMAT", format)
	t.Setenv("LOG_LEVEL", level)

	var buf bytes.Buffer
	prevOut, prevDefault := Output, slog.Default()
	Output = &buf
	t.Cleanup(func() {
		Output = prevOut
		slog.SetDefault(prevDefault)
	})
	return Setup(), &buf
}

func TestSetupDefaults(t *testing.T) {
	l, buf := setup(t, "", "")
	if l != slog.Default() {
		t.Fatal("Setup must install the logger as slog default")
	}
	if !l.Enabled(context.Background(), slog.LevelInfo) || l.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("default level must be info")
	}
	// An empty LOG_FORMAT falls back to text and warns about it.
	if !strings.Contains(buf.String(), "invalid LOG_FORMAT, using text") {
		t.Fatalf("output = %q", buf.String())
	}
	l.Info("hello")
	if !strings.Contains(buf.String(), "level=INFO msg=hello") {
		t.Fatalf("expected text format, got %q", buf.String())
	}
}

func TestSetupTextFormat(t *testing.T) {
	l, buf := setup(t, " Text ", "warn")
	if buf.Len() != 0 {
		t.Fatalf("no warnings expected, got %q", buf.String())
	}
	if l.Enabled(context.Background(), slog.LevelInfo) || !l.Enabled(context.Background(), slog.LevelWarn) {
		t.Fatal("level must be warn")
	}
	l.Warn("careful")
	if !strings.Contains(buf.String(), "level=WARN msg=careful") {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestSetupJSONDebug(t *testing.T) {
	l, buf := setup(t, "json", "DEBUG")
	if !l.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("level must be debug")
	}

	// The first line is the "logger configured" debug record, with source.
	line, _, _ := strings.Cut(buf.String(), "\n")
	var rec map[string]any
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		t.Fatalf("expected JSON, got %q: %v", line, err)
	}
	if rec["msg"] != "logger configured" || rec["format"] != "json" || rec["level"] != "DEBUG" {
		t.Fatalf("record = %v", rec)
	}
	if _, ok := rec["source"]; !ok {
		t.Fatalf("AddSource must be enabled at debug: %v", rec)
	}
}

func TestSetupInvalidLevel(t *testing.T) {
	l, buf := setup(t, "json", "loud")
	if !l.Enabled(context.Background(), slog.LevelInfo) || l.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("invalid level must fall back to info")
	}
	if !strings.Contains(buf.String(), "invalid LOG_LEVEL, using info") || !strings.Contains(buf.String(), `"value":"loud"`) {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestParseLevel(t *testing.T) {
	cases := map[string]slog.Level{"debug": slog.LevelDebug, "INFO": slog.LevelInfo, "Warn": slog.LevelWarn, "error": slog.LevelError}
	for in, want := range cases {
		got, err := parseLevel(in)
		if err != nil || got != want {
			t.Errorf("parseLevel(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parseLevel("nope"); err == nil {
		t.Error("parseLevel(nope) must fail")
	}
}

func TestIntoAndFrom(t *testing.T) {
	if From(context.Background()) != slog.Default() {
		t.Fatal("From without logger must return slog.Default")
	}
	l := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	if From(Into(context.Background(), l)) != l {
		t.Fatal("From must return the logger stored by Into")
	}
}
