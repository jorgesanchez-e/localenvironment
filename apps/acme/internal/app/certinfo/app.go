package certinfo

import (
	"context"
	"fmt"
	"time"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
)

type Repository interface {
	Load(ctx context.Context, cert *certs.Cert) error
	List(ctx context.Context) ([]certs.Cert, error)
}

type App struct {
	repo Repository
}

type CertInfo struct {
	Domain   string
	NotAfter time.Time
}

func New(repo Repository) *App {
	return &App{
		repo: repo,
	}
}

func (app *App) List(ctx context.Context) ([]CertInfo, error) {
	certificates, err := app.repo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("certinfo: unable to list certificates, error:%q", err)
	}

	info := make([]CertInfo, 0, len(certificates))
	for _, c := range certificates {
		notAfter, err := c.NotAfter()
		if err != nil {
			return nil, fmt.Errorf("certinfo: unable to get noafter info of certificate:%q, error:%q", c.Domain(), err)
		}
		info = append(info, CertInfo{
			Domain:   c.Domain(),
			NotAfter: notAfter,
		})
	}

	return info, nil
}
