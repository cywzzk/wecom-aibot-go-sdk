package logger

import (
	"fmt"
	"os"
	"time"
)

// Logger 日志接口。SDK 内部通过该接口输出日志，可由调用方自定义实现替换。
type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// DefaultLogger 默认日志实现，带时间戳和前缀，输出到 stderr。
type DefaultLogger struct {
	prefix string
}

// NewDefaultLogger 创建默认 Logger，prefix 为空时使用 "AiBotSDK"。
func NewDefaultLogger(prefix string) *DefaultLogger {
	if prefix == "" {
		prefix = "AiBotSDK"
	}
	return &DefaultLogger{prefix: prefix}
}

func (l *DefaultLogger) output(level, msg string, args ...any) {
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	line := fmt.Sprintf("[%s] [%s] [%s] %s", ts, l.prefix, level, msg)
	if len(args) > 0 {
		line += " " + fmt.Sprint(args...)
	}
	fmt.Fprintln(os.Stderr, line)
}

func (l *DefaultLogger) Debug(msg string, args ...any) { l.output("DEBUG", msg, args...) }
func (l *DefaultLogger) Info(msg string, args ...any)  { l.output("INFO", msg, args...) }
func (l *DefaultLogger) Warn(msg string, args ...any)  { l.output("WARN", msg, args...) }
func (l *DefaultLogger) Error(msg string, args ...any) { l.output("ERROR", msg, args...) }
