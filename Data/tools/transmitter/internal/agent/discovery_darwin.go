package agent

import (
	"bytes"
	"context"
	"os/exec"
	"time"

	"github.com/drs0me1/transmitter/internal/proto"
)

// ListListening shells out to lsof, which ships with macOS.
func ListListening(ctx context.Context) ([]proto.Service, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN").Output()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	return parseLsof(bytes.NewReader(out)), nil
}
