//go:build !linux && !darwin && !windows

package agent

import (
	"context"
	"errors"

	"github.com/drs0me1/transmitter/internal/proto"
)

// ListListening is not implemented on this platform.
func ListListening(ctx context.Context) ([]proto.Service, error) {
	return nil, errors.New("port keşfi bu platformda desteklenmiyor")
}
