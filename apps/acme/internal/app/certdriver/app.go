package certdriver

import (
	"context"
	"time"

	log "github.com/sirupsen/logrus"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
)

const (
	layout = "2006-01-02T15:04:05.000Z07:00"
)

var timeOutDuration = time.Hour * 12

type App struct {
	domains []string
	driver  certs.Driver
	repo    certs.Repository
}

func New(domains []string, driver certs.Driver, repo certs.Repository) *App {
	return &App{
		domains: domains,
		driver:  driver,
		repo:    repo,
	}
}

func (app *App) Run(ctx context.Context) <-chan struct{} {
	tlsCerts := make([]*certs.Cert, len(app.domains))
	for index, domain := range app.domains {
		ncert := certs.NewCert(domain)
		if err := app.repo.Load(ctx, ncert); err != nil {
			log.Errorf("app: unable to load cert info, domain:%q", domain)
		}
		tlsCerts[index] = ncert
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.run(ctx, tlsCerts)
	}()

	return done
}

func (app *App) run(ctx context.Context, tlsCerts []*certs.Cert) {
	log.Infof("starting the application, number of certs to maintain:%d", len(tlsCerts))

	for {
		appCtx, appCancel := context.WithTimeout(ctx, time.Minute*10)
		app.update(appCtx, tlsCerts)
		appCancel()

		nextCtx, nextCancel := getNextContextWithTimeOut(ctx)

		select {
		case <-ctx.Done():
			nextCancel()
			return
		case <-nextCtx.Done():
			nextCancel()
		}
	}
}

func (app *App) update(ctx context.Context, tlsCerts []*certs.Cert) {
	log.Info("app: getting certificates")
	if err := app.driver.Upsert(ctx, tlsCerts); err != nil {
		log.Errorf("app: driver upsert error:%q", err)
	}

	for _, c := range tlsCerts {
		if err := app.repo.Save(ctx, c); err != nil {
			log.Errorf("app: unable to save cert for domain %q, error:%q", c.Domain(), err)
		} else {
			log.Debugf("app: saved certificate for domain %q", c.Domain())
		}
	}
}

func getNextContextWithTimeOut(ctx context.Context) (context.Context, context.CancelFunc) {
	log.Debugf("app: next iteration will run at: %q utc", time.Now().Add(timeOutDuration).UTC().Format(layout))

	return context.WithTimeout(ctx, timeOutDuration)
}
