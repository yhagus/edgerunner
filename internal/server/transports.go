package server

import (
	"context"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	"edgerunner/internal/conf"
)

// NewTransports returns the API servers of a dual-transport project: HTTP and
// gRPC, serving the same services behind the same guard and observer.
func NewTransports(cfg *conf.Config, services Services, guard Guard, observer Observer) []transport.Server {
	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	services.live = &sync.WaitGroup{}
	return []transport.Server{
		patientServer{NewHTTPServer(cfg.HttpAddr, timeout, services, cfg.DocsEnabled, guard, observer), services.live},
		NewGRPCServer(cfg.GrpcAddr, timeout, services, guard, observer),
	}
}

// patientServer also waits for the connections that a handler took over, which
// http.Server forgets about. They say goodbye when the server shuts down.
type patientServer struct {
	*khttp.Server
	live *sync.WaitGroup
}

// Stop implements transport.Server.
func (s patientServer) Stop(ctx context.Context) error {
	err := s.Server.Stop(ctx)
	ended := make(chan struct{})
	go func() {
		s.live.Wait()
		close(ended)
	}()
	select {
	case <-ended:
	case <-ctx.Done(): // The process ends, and the connections with it.
	}
	return err
}
