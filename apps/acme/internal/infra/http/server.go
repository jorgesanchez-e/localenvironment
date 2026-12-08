package http

import (
	"context"
	"net"

	"net/http"
	"time"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var (
	defaultReadTimeOut     time.Duration = 5 * time.Second
	defaultWriteTimeOut    time.Duration = 5 * time.Second
	defaultShutDownTimeOut time.Duration = 3 * time.Second
)

type Repository interface {
	Load(ctx context.Context, cert *certs.Cert) error
	List(ctx context.Context) ([]certs.Cert, error)
}

type Server struct {
	repo       Repository
	httpServer http.Server

	shutDownTimeOut time.Duration
}

func New(repo Repository) *Server {
	server := Server{
		repo: repo,
	}

	router := gin.New()
	router.Use(gin.Recovery())

	public := router.Group("/api")
	{
		v1 := public.Group("/v1")
		{
			v1.GET("/healthcheck", server.healthz)
		}
	}

	private := router.Group("/api")
	{
		v1 := private.Group("/v1")
		{
			v1.GET("/certificates", server.list)
		}
	}

	server.shutDownTimeOut = defaultShutDownTimeOut

	server.httpServer = http.Server{
		Handler:      router,
		ReadTimeout:  defaultReadTimeOut,
		WriteTimeout: defaultWriteTimeOut,
	}

	return &server
}

func (s *Server) WithReadTimeOut(t time.Duration) *Server {
	s.httpServer.ReadTimeout = t
	return s
}

func (s *Server) WithWriteTimeOut(t time.Duration) *Server {
	s.httpServer.WriteTimeout = t
	return s
}

func (s *Server) WithShutDownTimeOut(t time.Duration) *Server {
	s.shutDownTimeOut = t
	return s
}

func (s *Server) Run(ctx context.Context, ln net.Listener) <-chan struct{} {
	done := make(chan struct{})
	baseContext, baseCancel := context.WithCancel(context.WithoutCancel(ctx))
	s.httpServer.BaseContext = func(l net.Listener) context.Context {
		return baseContext
	}

	chanErr := make(chan error, 1)
	go func() {
		chanErr <- s.httpServer.Serve(ln)
	}()

	go func() {
		defer close(done)
		defer baseCancel()

		select {
		case <-ctx.Done():
			log.Info("http: main process canceled")
		case err := <-chanErr:
			log.Errorf("http: server stopped unexpectedly, error:%q", err)
		}

		log.Info("http: trying to shutdown the server")

		shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer shutdownCancel()

		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			s.httpServer.Close()
			log.Errorf("http: shutdown error:%q, forcing close server", err)
			return
		}

		log.Info("http: server stopped")
	}()

	return done
}

type crtResponse struct {
	Domain    string    `json:"domain"`
	NotAfter  time.Time `json:"not_after"`
	CreatedAt time.Time `json:"not_before"`
}

func (s *Server) list(c *gin.Context) {
	crts, err := s.repo.List(c.Request.Context())
	if err != nil {
		log.Errorf("http: unable to list certificates, error:%q", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	if len(crts) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "none"})
		return
	}

	crtList := make([]crtResponse, 0, len(crts))
	for _, crt := range crts {
		noAfter, err := crt.NotAfter()
		if err != nil {
			log.Errorf("http: unable to get notafter info, cert:%q error:%q", crt.Domain(), err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}

		notBefore, err := crt.NotBefore()
		if err != nil {
			log.Errorf("http: unable to get notbefore info, cert:%q error:%q", crt.Domain(), err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}

		crtList = append(crtList, crtResponse{
			Domain:    crt.Domain(),
			NotAfter:  noAfter,
			CreatedAt: notBefore,
		})
	}

	list := struct {
		List []crtResponse `json:"certificate_list"`
	}{
		List: crtList,
	}

	c.JSON(http.StatusOK, list)
}

func (s *Server) healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
