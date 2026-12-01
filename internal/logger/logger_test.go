package logger

import (
	"bytes"
	"strings"
	"testing"
)

func TestLevels(t *testing.T) {
	tests := []struct {
		name  string
		level Level
		want  []string
		skip  []string
	}{
		{name: "debug", level: DebugLevel, want: []string{"DEBU d", "INFO i", "WARN w", "ERRO e"}},
		{name: "info", level: InfoLevel, want: []string{"INFO i", "WARN w", "ERRO e"}, skip: []string{"DEBU"}},
		{name: "error", level: ErrorLevel, want: []string{"ERRO e"}, skip: []string{"DEBU", "INFO", "WARN"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			l := New(&out, tt.level)
			l.Debug("d")
			l.Infof("%s", "i")
			l.Warn("w")
			l.Errorf("%s", "e")
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("output missing %q: %q", w, out.String())
				}
			}
			for _, s := range tt.skip {
				if strings.Contains(out.String(), s) {
					t.Errorf("output has %q below level: %q", s, out.String())
				}
			}
			if l.Level() != tt.level {
				t.Errorf("Level() = %v, want %v", l.Level(), tt.level)
			}
		})
	}
}
