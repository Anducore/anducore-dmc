package main

import (
	"encoding/json"
	"io"
	"sync"
	"time"
)

// jsonLogger substitui log/slog (Go 1.21+) no build legado: emite o mesmo
// formato de linha JSON para manter os logs parseáveis da mesma forma.
type jsonLogger struct {
	w  io.Writer
	mu sync.Mutex
}

func newJSONLogger(w io.Writer) *jsonLogger { return &jsonLogger{w: w} }

func (l *jsonLogger) log(level, msg string, kv ...any) {
	rec := map[string]any{"time": time.Now().Format(time.RFC3339Nano), "level": level, "msg": msg}
	for i := 0; i+1 < len(kv); i += 2 {
		if key, ok := kv[i].(string); ok {
			rec[key] = kv[i+1]
		}
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.w.Write(append(line, '\n'))
}

func (l *jsonLogger) Info(msg string, kv ...any) { l.log("INFO", msg, kv...) }
func (l *jsonLogger) Warn(msg string, kv ...any) { l.log("WARN", msg, kv...) }
