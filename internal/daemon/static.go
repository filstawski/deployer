package daemon

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/filstawski/deployer/internal/static"
)

// Static serves the files in dir until ctx is cancelled. It runs inside the
// container of a static site.
func Static(ctx context.Context, dir, listen string, log *slog.Logger) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	server := &http.Server{Addr: listen, Handler: static.Handler(root, log), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	errs := make(chan error, 1)
	go func() { errs <- server.ListenAndServe() }()
	log.Info("serving static files", "listen", listen)
	select {
	case <-ctx.Done():
		err = nil
	case err = <-errs:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server.Shutdown(shutdown)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
