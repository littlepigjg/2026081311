package logger

import (
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"time"
)

type Level int

const (
	DEBUG Level = iota
	INFO
	WARN
	ERROR
)

type Logger struct {
	mu       sync.RWMutex
	level    Level
	output   io.Writer
	logger   *log.Logger
	prefix   string
	showTime bool
}

var (
	defaultLogger *Logger
	once          sync.Once
)

func init() {
	defaultLogger = NewLogger(INFO, os.Stdout, "[rate-limiter] ")
}

func NewLogger(level Level, output io.Writer, prefix string) *Logger {
	l := &Logger{
		level:    level,
		output:   output,
		prefix:   prefix,
		showTime: true,
	}
	l.logger = log.New(output, prefix, 0)
	return l
}

func Default() *Logger {
	return defaultLogger
}

func SetDefault(l *Logger) {
	once.Do(func() {
		defaultLogger = l
	})
}

func (l *Logger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

func (l *Logger) SetOutput(output io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.output = output
	l.logger.SetOutput(output)
}

func (l *Logger) format(level, format string, args ...interface{}) string {
	timestamp := ""
	if l.showTime {
		timestamp = time.Now().Format("2006-01-02 15:04:05.000")
	}
	msg := fmt.Sprintf(format, args...)
	return fmt.Sprintf("[%s] [%s] %s", timestamp, level, msg)
}

func (l *Logger) Debug(format string, args ...interface{}) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.level <= DEBUG {
		l.logger.Println(l.format("DEBUG", format, args...))
	}
}

func (l *Logger) Info(format string, args ...interface{}) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.level <= INFO {
		l.logger.Println(l.format("INFO", format, args...))
	}
}

func (l *Logger) Warn(format string, args ...interface{}) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.level <= WARN {
		l.logger.Println(l.format("WARN", format, args...))
	}
}

func (l *Logger) Error(format string, args ...interface{}) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.level <= ERROR {
		l.logger.Println(l.format("ERROR", format, args...))
	}
}

func (l *Logger) Debugf(format string, args ...interface{}) {
	l.Debug(format, args...)
}

func (l *Logger) Infof(format string, args ...interface{}) {
	l.Info(format, args...)
}

func (l *Logger) Warnf(format string, args ...interface{}) {
	l.Warn(format, args...)
}

func (l *Logger) Errorf(format string, args ...interface{}) {
	l.Error(format, args...)
}

func Debug(format string, args ...interface{}) {
	defaultLogger.Debug(format, args...)
}

func Info(format string, args ...interface{}) {
	defaultLogger.Info(format, args...)
}

func Warn(format string, args ...interface{}) {
	defaultLogger.Warn(format, args...)
}

func Error(format string, args ...interface{}) {
	defaultLogger.Error(format, args...)
}

func Debugf(format string, args ...interface{}) {
	defaultLogger.Debugf(format, args...)
}

func Infof(format string, args ...interface{}) {
	defaultLogger.Infof(format, args...)
}

func Warnf(format string, args ...interface{}) {
	defaultLogger.Warnf(format, args...)
}

func Errorf(format string, args ...interface{}) {
	defaultLogger.Errorf(format, args...)
}