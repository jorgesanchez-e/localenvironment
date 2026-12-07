package main

import (
	"context"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/app/certdriver"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/acme"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/domains"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/http"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/store"
	"github.com/jorgesanchez-e/localenvironment/pkg/config"

	log "github.com/sirupsen/logrus"
)

const (
	logLevelKey   string = "acme.log-level"
	httpConfigKey string = "acme.http-port"
)

type useCases struct {
	httpListener net.Listener
	app          *certdriver.App
	httpServer   *http.Server
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)

	uc := setup(ctx)
	appDone := uc.app.Run(ctx)
	httpDone := uc.httpServer.Run(ctx, uc.httpListener)

	<-ctx.Done()
	stop()

	<-appDone
	<-httpDone

	log.Info("application stopped")
}

func setup(ctx context.Context) useCases {
	cnf, err := config.New()
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	setLogs(cnf)

	cnfDomains, err := domains.New(cnf)
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	repository, err := store.NewService(ctx, cnf)
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	certManager, err := acme.New(ctx, cnf)
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	httpAddress := ""
	if err := cnf.Get(httpConfigKey, &httpAddress); err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	if httpAddress == "" {
		log.Error("invalid http address")
		os.Exit(-1)
	}

	listener, err := net.Listen("tcp", httpAddress)
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	return useCases{
		app: certdriver.New(cnfDomains, certManager, repository),
		httpServer: http.New(repository).
			WithReadTimeOut(time.Second * 5).
			WithWriteTimeOut(time.Second * 2).
			WithShutDownTimeOut(time.Second * 4),
		httpListener: listener,
	}
}

type configurator interface {
	Get(string, any) error
}

func setLogs(cnf configurator) {
	log.SetFormatter(&log.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02T15:04:05.000Z07:00",
		DisableColors:   true},
	)

	log.SetLevel(log.DebugLevel)

	logLevel := ""
	if err := cnf.Get(logLevelKey, &logLevel); err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	switch strings.ToLower(strings.Trim(logLevel, " ")) {
	case "debug":
		log.SetLevel(log.DebugLevel)
	case "error":
		log.SetLevel(log.ErrorLevel)
	}
}
