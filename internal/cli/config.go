package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/fileutil"
)

func runConfig(c *client, opts options, stdin io.Reader, out io.Writer) error {
	if len(opts.positionals) == 0 {
		cfg, _, err := fetchConfig(c)
		if err != nil {
			return err
		}
		return writeJSON(out, cfg)
	}
	switch opts.positionals[0] {
	case "export":
		if len(opts.positionals) != 1 {
			return errors.New("用法: cubedock config export [--out FILE]")
		}
		cfg, _, err := fetchConfig(c)
		if err != nil {
			return err
		}
		raw, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return err
		}
		raw = append(raw, '\n')
		if path := strings.TrimSpace(opts.out); path != "" {
			if err := fileutil.Replace(path, raw, 0600); err != nil {
				return err
			}
			fmt.Fprintf(out, "已写入 %s\n", path)
			return nil
		}
		_, err = out.Write(raw)
		return err
	case "apply":
		if len(opts.positionals) != 1 {
			return errors.New("用法: cubedock config apply --file FILE")
		}
		path := strings.TrimSpace(opts.file)
		if path == "" {
			return errors.New("config apply 需要 --file（- 表示标准输入）")
		}
		raw, err := readInput(path, stdin, 256*1024)
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		var next config.Config
		if err := decoder.Decode(&next); err != nil {
			return fmt.Errorf("配置 JSON 无效: %w", err)
		}
		_, revision, err := fetchConfig(c)
		if err != nil {
			return err
		}
		body := map[string]any{"config": next, "revision": revision}
		response, err := c.do(http.MethodPost, "/api/config", body)
		if err != nil {
			return err
		}
		return printResponse(out, response)
	case "get":
		if len(opts.positionals) != 2 {
			return errors.New("用法: cubedock config get FIELD")
		}
		cfg, _, err := fetchConfig(c)
		if err != nil {
			return err
		}
		value, err := getConfigField(cfg, opts.positionals[1])
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, value)
		return err
	case "set":
		if len(opts.positionals) != 3 {
			return errors.New("用法: cubedock config set FIELD VALUE")
		}
		cfg, revision, err := fetchConfig(c)
		if err != nil {
			return err
		}
		path, value := opts.positionals[1], opts.positionals[2]
		if err := setConfigField(&cfg, path, value); err != nil {
			return err
		}
		body := map[string]any{"config": cfg, "revision": revision}
		response, err := c.do(http.MethodPost, "/api/config", body)
		if err != nil {
			return err
		}
		return printResponse(out, response)
	default:
		return fmt.Errorf("未知配置操作: %s", opts.positionals[0])
	}
}

func fetchConfig(c *client) (config.Config, uint64, error) {
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return config.Config{}, 0, err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return config.Config{}, 0, err
	}
	return status.Config, status.ConfigRevision, nil
}
