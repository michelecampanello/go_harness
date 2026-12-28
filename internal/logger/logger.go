package logger

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

type Logger struct {
	mu        sync.Mutex
	out       io.Writer
	level     Level
	prefix    string
	timestamp bool
}

func New(out io.Writer, level Level) *Logger {
	return &Logger{
		out:       out,
		level:     level,
		timestamp: true,
	}
}

func (l *Logger) SetLevel(newLevel Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = newLevel
}

func (l *Logger) log(level Level, format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if level < l.level {
		return
	}

	var timestamp string
	if l.timestamp {
		timestamp = fmt.Sprintf("[%s] ", time.Now().Format("15:04:05"))
	}

	msg := fmt.Sprintf(format, args...)

	line := timestamp + msg
	if l.prefix != "" {
		line = "[" + l.prefix + "] " + line
	}

	fmt.Fprintln(l.out, line)
}

func (l *Logger) Debug(format string, args ...any) {
	l.log(LevelDebug, format, args...)
}

func (l *Logger) Info(format string, args ...any) {
	l.log(LevelInfo, format, args...)
}

func (l *Logger) Warn(format string, args ...any) {
	l.log(LevelWarn, format, args...)
}

func (l *Logger) Error(format string, args ...any) {
	l.log(LevelError, format, args...)
}

func Stderr(level Level) *Logger {
	return New(os.Stderr, level)
}

func Stdout(level Level) *Logger {
	return New(os.Stdout, level)
}

// WithPrefix crea un nuovo logger con un prefisso
func (l *Logger) WithPrefix(prefix string) *Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &Logger{out: l.out, level: l.level, prefix: prefix, timestamp: l.timestamp}
}

// WithOut cambia l'output del logger
func (l *Logger) WithOut(out io.Writer) *Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	return &Logger{out: out, level: l.level, prefix: l.prefix, timestamp: l.timestamp}
}
