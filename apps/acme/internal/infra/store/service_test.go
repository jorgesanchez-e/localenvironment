package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-viper/mapstructure/v2"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
	"github.com/stretchr/testify/assert"
)

type configMock struct {
	data map[string]any
	err  error
}

func (c configMock) Get(key string, value any) error {
	if c.err != nil {
		return c.err
	}

	data, ok := c.data[key]
	if !ok {
		return fmt.Errorf("key not found:%s", key)
	}

	err := mapstructure.Decode(data, value)
	return err
}

func Test_New(t *testing.T) {
	testCases := []struct {
		name          string
		config        func(t *testing.T) configMock
		expectedError string
	}{
		{
			name: "permission-error",
			config: func(t *testing.T) configMock {
				return configMock{
					err: errors.New("key not found"),
				}
			},
			expectedError: "config error",
		},
		{
			name: "sqlite-file-error",
			config: func(t *testing.T) configMock {
				dir := t.TempDir()
				file := filepath.Join(dir, "my.db")

				if err := os.WriteFile(file, nil, 0o600); err != nil {
					t.Fatal(err)
				}

				if err := os.Chmod(file, 0000); err != nil {
					t.Fatal(err)
				}

				return configMock{
					err: nil,
					data: map[string]any{
						"acme.store": storeConfig{
							Type: "sqlite",
							SQLite: &sqliteConfig{
								File: file,
							},
						},
					},
				}
			},
			expectedError: "unable to open database",
		},
		{
			name: "success-case",
			config: func(t *testing.T) configMock {
				dir := t.TempDir()
				file := filepath.Join(dir, "my.db")

				return configMock{
					err: nil,
					data: map[string]any{
						"acme.store": storeConfig{
							Type: "sqlite",
							SQLite: &sqliteConfig{
								File: file,
							},
						},
					},
				}
			},
		},
	}

	for _, tc := range testCases {
		expectedError := tc.expectedError
		cnf := tc.config(t)
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			service, err := NewService(ctx, cnf)

			if expectedError == "" {
				assert.NotNil(t, service)
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, expectedError)
				assert.Nil(t, service)
			}
		})
	}
}

type mockRepository struct {
	saveCalled bool
	loadCalled bool
	listCalled bool
}

func (m *mockRepository) Save(ctx context.Context, cert *certs.Cert) error {
	m.saveCalled = true
	return nil
}

func (m *mockRepository) Load(ctx context.Context, cert *certs.Cert) error {
	m.loadCalled = true
	return nil
}

func (m *mockRepository) List(ctx context.Context) ([]certs.Cert, error) {
	m.listCalled = true
	return nil, nil
}

func Test_Service_Save(t *testing.T) {
	repo := &mockRepository{}
	s := &Service{
		driver: repo,
	}

	ctx := context.Background()

	err := s.Save(ctx, &certs.Cert{})
	assert.NoError(t, err)
	assert.Equal(t, true, repo.saveCalled)

	err = s.Load(ctx, &certs.Cert{})
	assert.NoError(t, err)
	assert.Equal(t, true, repo.loadCalled)

	_, err = s.List(ctx)
	assert.NoError(t, err)
	assert.Equal(t, true, repo.listCalled)
}
