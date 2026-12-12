package agent

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/svc"
)

// RunAsService runs fn under the service control manager when the process
// was started as a Windows service; otherwise it returns (false, nil) and
// the caller runs fn as an ordinary process. A service has no console, so
// the standard logger is redirected to logPath (appended) while it runs.
func RunAsService(name, logPath string, fn func(ctx context.Context) error) (bool, error) {
	isSvc, err := svc.IsWindowsService()
	if err != nil || !isSvc {
		return false, nil
	}
	if logPath != "" {
		os.MkdirAll(filepath.Dir(logPath), 0o700)
		// Left open on purpose: main still logs the final error after we return.
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			log.SetOutput(f)
		}
	}
	h := &serviceHandler{fn: fn}
	if err := svc.Run(name, h); err != nil {
		return true, err
	}
	return true, h.err
}

// serviceHandler maps SCM control requests onto a context: Stop/Shutdown
// cancel it and wait for fn to return before reporting Stopped.
type serviceHandler struct {
	fn  func(ctx context.Context) error
	err error
}

func (h *serviceHandler) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.fn(ctx) }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-done:
			// fn ended on its own: an error here is a real failure, which the
			// service-specific exit code 1 reports so SCM failure actions can
			// restart the service.
			s <- svc.Status{State: svc.Stopped}
			if err != nil && !errors.Is(err, context.Canceled) {
				h.err = err
				log.Printf("ajan hata ile durdu: %v", err)
				return true, 1
			}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending, WaitHint: 10000}
				cancel()
				<-done
				log.Printf("servis durduruldu")
				s <- svc.Status{State: svc.Stopped}
				return false, 0
			}
		}
	}
}
