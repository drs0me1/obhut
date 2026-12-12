//go:build !windows

package agent

import "context"

// RunAsService is a no-op outside Windows: the agent is always a plain
// process there (systemd, launchd or a shell own its lifetime).
func RunAsService(name, logPath string, fn func(ctx context.Context) error) (bool, error) {
	return false, nil
}
