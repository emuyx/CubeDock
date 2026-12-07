package engine

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	logMaxBytes int64 = 10 << 20
	logBackups        = 3
)

// rotatingLog is an io.Writer that rotates cubedock.log after it grows past
// maxBytes, keeping a small number of numbered backups. Debug logging can run
// for weeks, so an unbounded log file is not acceptable.
type rotatingLog struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	backups  int
	file     *os.File
	size     int64
}

func openLog(dir, override string) (*log.Logger, *rotatingLog, error) {
	logDir := strings.TrimSpace(override)
	if logDir == "" {
		logDir = filepath.Join(dir, "logs")
	}
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return nil, nil, err
	}
	writer, err := newRotatingLog(filepath.Join(logDir, "cubedock.log"), logMaxBytes, logBackups)
	if err != nil {
		return nil, nil, err
	}
	return log.New(writer, "", log.LstdFlags), writer, nil
}

func newRotatingLog(path string, maxBytes int64, backups int) (*rotatingLog, error) {
	writer := &rotatingLog{path: path, maxBytes: maxBytes, backups: backups}
	if err := writer.open(); err != nil {
		return nil, err
	}
	return writer, nil
}

func (w *rotatingLog) open() error {
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	// Correct the mode of a log file created by an older build or a restore.
	_ = file.Chmod(0600)
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	w.file = file
	w.size = info.Size()
	if w.maxBytes > 0 && w.size >= w.maxBytes {
		return w.rotateLocked()
	}
	return nil
}

func (w *rotatingLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.maxBytes > 0 && w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLog) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if w.backups > 0 {
		_ = os.Remove(w.backupPath(w.backups))
		for index := w.backups - 1; index >= 1; index-- {
			_ = os.Rename(w.backupPath(index), w.backupPath(index+1))
		}
		_ = os.Rename(w.path, w.backupPath(1))
	} else {
		_ = os.Remove(w.path)
	}
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_ = file.Chmod(0600)
	w.file = file
	w.size = 0
	return nil
}

func (w *rotatingLog) backupPath(index int) string {
	return w.path + "." + strconv.Itoa(index)
}

// Close flushes and closes the current log file.
func (w *rotatingLog) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// Path returns the current log file path.
func (w *rotatingLog) Path() string { return w.path }
