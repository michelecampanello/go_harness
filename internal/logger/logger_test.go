package logger

import (
	"bytes"
	"strings"
	"testing"
)

func TestLoggerLevels(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, LevelWarn)

	logger.Debug("debug message")
	logger.Info("info message")
	logger.Warn("warn message")
	logger.Error("error message")

	if !strings.Contains(buf.String(), "warn message") {
		t.Error("should contain warn message")
	}
	if strings.Contains(buf.String(), "debug message") {
		t.Error("should not contain debug message")
	}
	if !strings.Contains(buf.String(), "error message") {
		t.Error("should contain error message")
	}
}

func TestLoggerWithPrefix(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, LevelInfo).WithPrefix("TEST")

	logger.Info("test message")

	if !strings.Contains(buf.String(), "TEST") {
		t.Error("should contain prefix")
	}
}

func TestLoggerWithOut(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, LevelInfo)
	_ = logger.WithOut(&buf)

	logger.Info("test message")

	if !strings.Contains(buf.String(), "test message") {
		t.Error("should write to new output")
	}
}

func TestLoggerTimestamp(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, LevelInfo).WithPrefix("TEST")

	logger.Info("test message")

	if !strings.Contains(buf.String("15:04:05") {
		t.Error("should contain timestamp")
	}
}
