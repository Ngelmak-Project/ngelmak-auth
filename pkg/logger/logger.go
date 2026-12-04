package logger

import (
	"fmt"
	"log"
	"os"
	"time"
)

const (
	COLOR_RESET = "\033[0m"
	COLOR_WARN  = "\033[33m"
	COLOR_INFO  = "\033[35m"
	COLOR_DEBUG = "\033[36m"
	COLOR_ERROR = "\033[91m"
)

type Level int

const (
	DEBUG Level = iota
	INFO
	WARN
	ERROR
)

type Logger struct {
	logger *log.Logger
	level  Level
}

// Exported global logger instance
var Log *Logger

// Init initializes the global logger with a chosen level
func Init(level Level) {
	Log = &Logger{
		logger: log.New(os.Stdout, "", 0),
		level:  level,
	}
}

func (l *Logger) logMessage(level Level, color string, label string, format string, args ...interface{}) {
	if level < l.level {
		return
	}
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	msg := fmt.Sprintf(format, args...)
	l.logger.Printf("%s %s[%s]%s %s\n", timestamp, color, label, COLOR_RESET, msg)
}

func (l *Logger) Debug(format string, args ...interface{}) {
	l.logMessage(DEBUG, COLOR_DEBUG, "DEBUG", format, args...)
}

func (l *Logger) Info(format string, args ...interface{}) {
	l.logMessage(INFO, COLOR_INFO, "INFO", format, args...)
}

func (l *Logger) Warn(format string, args ...interface{}) {
	l.logMessage(WARN, COLOR_WARN, "WARN", format, args...)
}

func (l *Logger) Error(format string, args ...interface{}) {
	l.logMessage(ERROR, COLOR_ERROR, "ERROR", format, args...)
}
