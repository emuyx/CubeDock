package engine

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

func openLog(dir, override string) (*log.Logger, *os.File, error) {
	logDir := strings.TrimSpace(override)
	if logDir == "" {
		logDir = filepath.Join(dir, "logs")
	}
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return nil, nil, err
	}
	file, err := os.OpenFile(filepath.Join(logDir, "cubedock.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, nil, err
	}
	// Correct the mode of a log file created by an older build or a restore.
	_ = file.Chmod(0600)
	return log.New(file, "", log.LstdFlags), file, nil
}
