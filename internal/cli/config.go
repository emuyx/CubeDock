package cli

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/emuyx/cubedock/internal/core"
)

func runConfig(c *client, _ options, out io.Writer) error {
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return err
	}
	return writeJSON(out, status.Config)
}
