package rest

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/justinas/alice"

	"umix/internal/logger"
	"umix/internal/transport/rest/api"
	"umix/internal/transport/rest/middleware"
)

type ServerConfig struct {
	Host              string
	Port              int
	ReadHeaderTimeout time.Duration
	LogHttpErrors     bool
}

func (o ServerConfig) Equals(other ServerConfig) bool {
	return reflect.DeepEqual(o, other)
}

type APIConfig struct {
	ResponseTimeout           time.Duration
	DebugLogProcessedRequests bool
}

func (o APIConfig) Equals(other APIConfig) bool {
	return reflect.DeepEqual(o, other)
}

const apiPrefix = "/api"

func RootHandler(
	log *slog.Logger,
	apiImpl api.ServerInterface,
	cfg APIConfig,
) http.Handler {
	spec, err := api.GetSwagger()
	if err != nil {
		panic("parsing swagger spec: " + err.Error())
	}

	apiHandler := api.HandlerWithOptions(
		apiImpl,
		api.StdHTTPServerOptions{
			BaseRouter: http.NewServeMux(),
			// this func probably won't be called,
			// OAPIValidator should handle all validation errors
			ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				log.Warn(
					"unexpected use of ErrorHandlerFunc",
					slog.String("error", err.Error()),
					slog.String("url", r.URL.String()),
				)

				api.WriteErrorResponse(w, r, api.DefaultInternalError)
			},
		},
	)

	globalMiddlewares := []alice.Constructor{
		middleware.LoggerWithTraceIDCtx(log),
		middleware.Recover(log),
	}

	apiMiddlewares := []alice.Constructor{
		middleware.UseIf(
			cfg.DebugLogProcessedRequests,
			middleware.DebugLogProcessedRequests(log),
		),
		middleware.Timeout(cfg.ResponseTimeout),
		middleware.OAPIValidator(spec),
	}

	apiHandler = alice.New(apiMiddlewares...).Then(apiHandler)

	mux := http.NewServeMux()

	mux.Handle(
		apiPrefix+"/",
		http.StripPrefix(apiPrefix, apiHandler),
	)

	return alice.New(globalMiddlewares...).Then(mux)
}

type Server struct {
	log *slog.Logger
	srv *http.Server
}

func NewServer(
	log *slog.Logger,
	h http.Handler,
	cfg ServerConfig,
) *Server {
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:           NewDynamicHandler(h),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
	}

	if cfg.LogHttpErrors {
		srv.ErrorLog = logger.SlogToStdLog(log, slog.LevelError)
	}

	m := &Server{
		log: log,
		srv: srv,
	}

	return m
}

func (s *Server) Serve() error {
	ln, err := net.Listen("tcp", s.srv.Addr)
	if err != nil {
		return err
	}

	if err := s.srv.Serve(ln); err != nil &&
		!errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

func (s *Server) SwapHandler(newHandler http.Handler) {
	s.srv.Handler.(*DynamicHandler).Swap(newHandler)
}

const shutdownTimeout = 30 * time.Second

func (s *Server) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, shutdownTimeout)
	defer cancel()

	return s.srv.Shutdown(ctx)
}

func (s *Server) Addr() string {
	return s.srv.Addr
}

type DynamicHandler struct {
	h atomic.Pointer[http.Handler]
}

func NewDynamicHandler(h http.Handler) *DynamicHandler {
	d := &DynamicHandler{}
	d.h.Store(&h)

	return d
}

func (d *DynamicHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*d.h.Load()).ServeHTTP(w, r)
}

func (d *DynamicHandler) Swap(h http.Handler) {
	d.h.Store(&h)
}
