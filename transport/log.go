package transport

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
)

var (
	logMu     sync.Mutex
	Logger    *log.Logger
	logOutput *rotatingLog
)

type rotatingLog struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	size     int64
	maxSize  int64
	maxFiles int
}

func (w *rotatingLog) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size+int64(len(data)) > w.maxSize {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(data)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLog) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	if err := w.destroyExpiredBackups(); err != nil {
		return err
	}
	backupCount := w.maxFiles - 1
	for index := backupCount - 1; index >= 1; index-- {
		source := w.path + "." + strconv.Itoa(index)
		destination := w.path + "." + strconv.Itoa(index+1)
		if err := os.Rename(source, destination); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if backupCount > 0 {
		if err := os.Rename(w.path, w.path+".1"); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err == nil {
		w.file = file
		w.size = 0
	}
	return err
}

func (w *rotatingLog) destroyExpiredBackups() error {
	matches, err := filepath.Glob(w.path + ".*")
	if err != nil {
		return err
	}
	for _, path := range matches {
		index, err := strconv.Atoi(strings.TrimPrefix(path, w.path+"."))
		if err != nil || index < w.maxFiles {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (w *rotatingLog) Close() error { w.mu.Lock(); defer w.mu.Unlock(); return w.file.Close() }

func Debug(format string, v ...any) {
	if Config.LogLevel == "debug" {
		emit(os.Stdout, "DEBUG", "\033[90m", fmt.Sprintf(format, v...))
	}
}

func Info(format string, v ...any) {
	if Config.LogLevel != "error" && Config.LogLevel != "warn" {
		emit(os.Stdout, "INFO", "\033[36m", fmt.Sprintf(format, v...))
	}
}

func Warn(format string, v ...any) {
	if Config.LogLevel != "error" {
		emit(os.Stderr, "WARN", colorYellow, fmt.Sprintf(format, v...))
	}
}

func Error(format string, v ...any) {
	emit(os.Stderr, "ERROR", colorRed, fmt.Sprintf(format, v...))
}

var logEscaper = strings.NewReplacer("\r", "\\r", "\n", "\\n", "\x1b", "\\x1b")

const logTimeLayout = "2006-01-02 15:04:05.000"

func emit(out *os.File, level, color, msg string) {
	logMu.Lock()
	defer logMu.Unlock()
	// Before startup, command errors are plain diagnostics on stderr.
	if Logger == nil {
		fmt.Fprintln(out, level+": "+msg)
		return
	}
	stamp := time.Now().Format(logTimeLayout)
	label := fmt.Sprintf("%-7s", "["+level+"]")
	msg = logEscaper.Replace(msg)
	if err := Logger.Output(2, stamp+" "+label+" "+msg); err != nil {
		fmt.Fprintln(os.Stderr, "Error writing log:", err)
	}
	if Config.LogColor && isTerminal(out) {
		label = color + label + colorReset
	}
	fmt.Fprintln(out, stamp, label, msg)
}

func isTerminal(out *os.File) bool {
	info, err := out.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func Log() error {
	logPath := Config.LogPath
	if err := os.MkdirAll(filepath.Dir(logPath), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	logOutput = &rotatingLog{
		path: logPath, file: f, maxSize: Config.MaxLogSize, maxFiles: Config.MaxLogFiles,
	}
	if info, statErr := f.Stat(); statErr == nil {
		logOutput.size = info.Size()
	}
	Logger = log.New(logOutput, "", 0)
	return nil
}

func CloseLog() {
	logMu.Lock()
	defer logMu.Unlock()
	if logOutput != nil {
		_ = logOutput.Close()
		Logger, logOutput = nil, nil
	}
}
