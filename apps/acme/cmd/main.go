package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/app"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/acme"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/domains"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/infra/store"
	"github.com/jorgesanchez-e/localenvironment/pkg/config"
	log "github.com/sirupsen/logrus"
)

const (
	logLevelKey string = "acme.log-level"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	appDriver := setup(ctx)
	done := appDriver.Run(ctx)

	<-ctx.Done()
	stop()

	<-done
	log.Info("application stopped")
}

func setup(ctx context.Context) *app.App {
	log.SetFormatter(&log.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02T15:04:05.000Z07:00",
		DisableColors:   true},
	)

	log.SetLevel(log.DebugLevel)

	cnf, err := config.New()
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	logLevel := ""
	if err = cnf.Get(logLevelKey, &logLevel); err != nil {
		log.Error(err)
		os.Exit(-1)
	}

	switch strings.ToLower(strings.Trim(logLevel, " ")) {
	case "debug":
		log.SetLevel(log.DebugLevel)
	case "error":
		log.SetLevel(log.ErrorLevel)
	}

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

	return app.New(cnfDomains, certManager, repository)
}
