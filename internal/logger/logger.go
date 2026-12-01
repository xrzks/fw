// Package logger writes fw's leveled, styled status lines.
package logger

import (
	"fmt"
	"io"
	"sync"

	"charm.land/lipgloss/v2"
)

// Level is the severity of a log line.
type Level int

const (
	DebugLevel Level = iota
	InfoLevel
	WarnLevel
	ErrorLevel
)

var labels = map[Level]lipgloss.Style{
	DebugLevel: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("63")).SetString("DEBU"),
	InfoLevel:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).SetString("INFO"),
	WarnLevel:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("192")).SetString("WARN"),
	ErrorLevel: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("204")).SetString("ERRO"),
}

// Logger writes lines at or above its level to w. It is safe for concurrent
// use. Write errors are ignored: a log line that can't be written can't be
// reported anywhere else either.
type Logger struct {
	mu    sync.Mutex
	w     io.Writer
	level Level
}

// New returns a logger writing to w at the given minimum level.
func New(w io.Writer, level Level) *Logger {
	return &Logger{w: w, level: level}
}

// Level reports the minimum level the logger writes.
func (l *Logger) Level() Level {
	return l.level
}

func (l *Logger) log(level Level, msg string) {
	if level < l.level {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = lipgloss.Fprintln(l.w, labels[level].String()+" "+msg)
}

func (l *Logger) Debug(msg string) { l.log(DebugLevel, msg) }
func (l *Logger) Info(msg string)  { l.log(InfoLevel, msg) }
func (l *Logger) Warn(msg string)  { l.log(WarnLevel, msg) }
func (l *Logger) Error(msg string) { l.log(ErrorLevel, msg) }

func (l *Logger) Debugf(format string, args ...any) { l.log(DebugLevel, fmt.Sprintf(format, args...)) }
func (l *Logger) Infof(format string, args ...any)  { l.log(InfoLevel, fmt.Sprintf(format, args...)) }
func (l *Logger) Warnf(format string, args ...any)  { l.log(WarnLevel, fmt.Sprintf(format, args...)) }
func (l *Logger) Errorf(format string, args ...any) { l.log(ErrorLevel, fmt.Sprintf(format, args...)) }
