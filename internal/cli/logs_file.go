package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	defaultLogLines = 200
	maxLogLines     = 10000
	maxLogTailBytes = 8 << 20
)

// runLogFile tails <data-dir>/logs/cubedock.log (or an explicit --log-file)
// instead of the in-memory event ring. It reads the last lines first and can
// keep following the file, including simple truncation/rotation.
func runLogFile(c *client, opts options, out, stderr io.Writer) error {
	path, err := resolveLogPath(c, opts)
	if err != nil {
		return err
	}
	limit := opts.limit
	if limit == 0 {
		limit = defaultLogLines
	}
	if limit > maxLogLines {
		limit = maxLogLines
	}
	lines, offset, err := tailLogLines(path, limit)
	if err != nil {
		return err
	}
	if err := printLogLines(out, lines, opts.json); err != nil {
		return err
	}
	if !opts.follow {
		return nil
	}
	return followLogFile(path, offset, out, stderr, opts.json)
}

func resolveLogPath(c *client, opts options) (string, error) {
	value := strings.TrimSpace(opts.logFile)
	if value != "" && !strings.EqualFold(value, "auto") {
		return value, nil
	}
	dir := strings.TrimSpace(opts.dataDir)
	if dir == "" {
		raw, err := c.do("GET", "/api/diagnostics", nil)
		if err != nil {
			return "", err
		}
		var diagnostics struct {
			Runtime struct {
				DataDir string `json:"data_dir"`
			} `json:"runtime"`
		}
		if err := json.Unmarshal(raw, &diagnostics); err != nil {
			return "", fmt.Errorf("解析诊断信息失败: %w", err)
		}
		dir = strings.TrimSpace(diagnostics.Runtime.DataDir)
	}
	if dir == "" {
		return "", errors.New("无法确定数据目录；请用 --log-file 指定日志文件")
	}
	path := filepath.Join(dir, "logs", "cubedock.log")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("读取日志文件失败: %w（可用 --log-file 指定路径）", err)
	}
	return path, nil
}

// tailLogLines returns the last limit lines and the current file offset. When
// the file is larger than maxLogTailBytes only the tail is read; a possibly
// partial first line is discarded in that case.
func tailLogLines(path string, limit int) ([]string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := info.Size()
	start := int64(0)
	if size > maxLogTailBytes {
		start = size - maxLogTailBytes
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil, 0, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, size-start))
	if err != nil {
		return nil, 0, err
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if start > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	for index := range lines {
		lines[index] = strings.TrimSuffix(lines[index], "\r")
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return lines, size, nil
}

func printLogLines(out io.Writer, lines []string, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(out).Encode(lines)
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}

func followLogFile(path string, offset int64, out, stderr io.Writer, asJSON bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		if file != nil {
			_ = file.Close()
		}
	}()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReader(file)
	var pending []byte
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	emit := func(line string) error {
		if asJSON {
			return json.NewEncoder(out).Encode(line)
		}
		_, err := fmt.Fprintln(out, line)
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		if file == nil {
			reopened, openErr := os.Open(path)
			if openErr != nil {
				fmt.Fprintf(stderr, "重新打开日志文件失败: %v\n", openErr)
				continue
			}
			file = reopened
			offset = 0
			pending = pending[:0]
			reader = bufio.NewReader(file)
		}
		info, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(stderr, "读取日志文件失败: %v\n", err)
			continue
		}
		current, currentErr := file.Stat()
		if currentErr == nil && (!os.SameFile(info, current) || info.Size() < offset) {
			// Truncated or replaced: close and reopen from the beginning on
			// the next tick.
			_ = file.Close()
			file = nil
			continue
		}
		for {
			chunk, readErr := reader.ReadBytes('\n')
			if len(chunk) > 0 {
				pending = append(pending, chunk...)
				offset += int64(len(chunk))
				if chunk[len(chunk)-1] == '\n' {
					line := strings.TrimSuffix(string(pending), "\n")
					line = strings.TrimSuffix(line, "\r")
					pending = pending[:0]
					if err := emit(line); err != nil {
						return err
					}
				}
			}
			if readErr != nil {
				break
			}
		}
	}
}
