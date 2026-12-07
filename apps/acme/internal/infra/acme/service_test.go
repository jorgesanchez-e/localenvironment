package acme

import (
	"context"
	"errors"
	"testing"

	"github.com/go-viper/mapstructure/v2"
	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
	"github.com/stretchr/testify/assert"
)

type mockConfig struct {
	t    *testing.T
	err  error
	data map[string]any
}

func (mc mockConfig) Get(key string, value any) error {
	if mc.err != nil {
		return mc.err
	}

	if mc.data == nil {
		mc.t.Fatal("mockConfig: data is nil")
	}

	data, ok := mc.data[key]
	if !ok {
		mc.t.Fatalf("mockConfig: key %q not found in data", key)
	}

	return mapstructure.Decode(data, value)
}

func Test_New(t *testing.T) {
	testCases := []struct {
		name          string
		cnf           mockConfig
		expectedError error
	}{
		{
			name: "config not found",
			cnf: mockConfig{
				t:   t,
				err: ErrConfigNotFound,
			},
			expectedError: ErrConfigNotFound,
		},
		{
			name: "no implementations found",
			cnf: mockConfig{
				t: t,
				data: map[string]any{
					acmeConfigKey: acmeConfig{
						Email:      "admin@example.com",
						PrimaryKey: "primary_key",
						LogLeve:    "info",
						AWSBackend: nil,
					},
				},
			},
			expectedError: ErrNoImplementationsFound,
		},
	}

	for _, tc := range testCases {
		expectedError := tc.expectedError
		config := tc.cnf

		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, err := New(ctx, config)

			if expectedError == nil {
				assert.NoError(t, err)
				assert.NotNil(t, s)
			} else {
				assert.ErrorIs(t, err, expectedError)
				assert.Nil(t, s)
			}
		})
	}
}

type mockDriver struct {
	err error
}

func (md *mockDriver) Upsert(ctx context.Context, certs []*certs.Cert) error {
	if md.err != nil {
		return md.err
	}

	return nil
}

func Test_Upsert(t *testing.T) {
	testCases := []struct {
		name          string
		certificates  []*certs.Cert
		service       *Service
		expectedError error
	}{
		{
			name: "empty-cert-upsert-error",
			certificates: func() []*certs.Cert {
				return []*certs.Cert{certs.NewCert("www.example.com")}
			}(),
			service: &Service{
				drivers: map[implementedDriver]certs.Driver{
					awsDriver: &mockDriver{
						err: errors.New("upsert error"),
					},
				},
			},
			expectedError: errors.New("upsert error"),
		},
		{
			name: "no-empty-cert-upsert-error",
			certificates: func() []*certs.Cert {
				c := certs.NewCert("www.example.com")
				c.SetPrivateKey([]byte("private_key"))
				c.SetCertificate([]byte("certificate"))
				c.SetIssuerCertificate([]byte("issuer_certificate"))
				return []*certs.Cert{c}
			}(),
			service: &Service{
				drivers: map[implementedDriver]certs.Driver{
					awsDriver: &mockDriver{
						err: errors.New("upsert error"),
					},
				},
			},
			expectedError: errors.New("upsert error"),
		},
		{
			name: "successful-upsert",
			certificates: func() []*certs.Cert {
				c := certs.NewCert("www.example.com")
				c.SetPrivateKey([]byte("private_key"))
				c.SetCertificate([]byte("certificate"))
				c.SetIssuerCertificate([]byte("issuer_certificate"))
				return []*certs.Cert{c}
			}(),
			service: &Service{
				drivers: map[implementedDriver]certs.Driver{
					awsDriver: &mockDriver{
						err: nil,
					},
				},
			},
			expectedError: nil,
		},
	}

	for _, tc := range testCases {
		s := tc.service
		certificates := tc.certificates
		expectedError := tc.expectedError

		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			err := s.Upsert(ctx, certificates)

			if expectedError == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, expectedError.Error())
			}
		})
	}
}
