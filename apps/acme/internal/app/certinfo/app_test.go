package certinfo

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var tnow = time.Now().UTC()

type mockRepository struct {
	crts []certs.Cert
	err  error
}

func (mr *mockRepository) Load(ctx context.Context, cert *certs.Cert) error {
	return mr.err
}

func (mr *mockRepository) List(ctx context.Context) ([]certs.Cert, error) {
	if mr.err != nil {
		return nil, mr.err
	}

	return mr.crts, nil
}

func Test_New(t *testing.T) {
	testCases := []struct {
		name string
		repo *mockRepository
	}{
		{
			name: "success-case",
			repo: &mockRepository{},
		},
	}

	for _, tc := range testCases {
		repo := tc.repo

		t.Run(tc.name, func(t *testing.T) {
			app := New(repo)

			assert.NotNil(t, app)
		})
	}
}

func Test_List(t *testing.T) {
	testCases := []struct {
		name           string
		repo           *mockRepository
		expectedResult []CertInfo
		expectedError  error
	}{
		{
			name: "successfull-case",
			repo: func() *mockRepository {
				return &mockRepository{
					crts: []certs.Cert{
						fillCert(t, "www.example.com", tnow, 1),
						fillCert(t, "vpn.example.com", tnow, 1),
						fillCert(t, "proxy.example.com", tnow, 1),
					},
				}
			}(),
			expectedResult: func() []CertInfo {
				c1 := fillCert(t, "www.example.com", tnow, 1)
				domain1 := c1.Domain()
				noAfter1, err := c1.NotAfter()
				require.NoError(t, err)

				c2 := fillCert(t, "vpn.example.com", tnow, 1)
				domain2 := c2.Domain()
				noAfter2, err := c2.NotAfter()
				require.NoError(t, err)

				c3 := fillCert(t, "proxy.example.com", tnow, 1)
				domain3 := c3.Domain()
				noAfter3, err := c3.NotAfter()
				require.NoError(t, err)

				return []CertInfo{
					{Domain: domain1, NotAfter: noAfter1},
					{Domain: domain2, NotAfter: noAfter2},
					{Domain: domain3, NotAfter: noAfter3},
				}
			}(),
		},
		{
			name: "list-error-case",
			repo: &mockRepository{
				err: errors.New("repository-error"),
			},
			expectedResult: nil,
			expectedError:  errors.New("certinfo: unable to list certificates, error:\"repository-error\""),
		},
		{
			name: "noafter-error",
			repo: func() *mockRepository {
				return &mockRepository{
					crts: []certs.Cert{
						fillCert(t, "www.example.com", time.Time{}, 0),
					},
				}
			}(),
			expectedResult: nil,
			expectedError:  errors.New("certinfo: unable to get noafter info of certificate:\"www.example.com\", error:\"invalid date\""),
		},
	}

	for _, tc := range testCases {
		expectedError := tc.expectedError
		expectedResult := tc.expectedResult
		repo := tc.repo

		t.Run(tc.name, func(t *testing.T) {
			app := New(repo)

			list, err := app.List(context.Background())
			if expectedError == nil {
				assert.NoError(t, err)
				assert.Equal(t, expectedResult, list)
			} else {
				assert.ErrorContains(t, err, expectedError.Error())
			}
		})
	}
}

func generateTestPEMByType(t *testing.T, blockType string, domain string, date time.Time, deltaHours int) []byte {
	t.Helper()

	cryptotest.SetGlobalRandom(t, uint64(1))

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("unable to generate primary key, type:%q", blockType)
	}

	switch blockType {
	case "CERTIFICATE":
		tpl := &x509.Certificate{
			SerialNumber: big.NewInt(1),
			Subject:      pkix.Name{CommonName: domain},
			NotBefore:    date.Add(-time.Hour * time.Duration(deltaHours)),
			NotAfter:     date.Add(time.Hour * time.Duration(deltaHours)),
			DNSNames:     []string{domain},
		}

		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
		if err != nil {
			t.Fatalf("unable to create the certificate, type:%q", blockType)
		}

		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	case "CERTIFICATE REQUEST", "NEW CERTIFICATE REQUEST":
		tpl := &x509.CertificateRequest{
			Subject:  pkix.Name{CommonName: domain},
			DNSNames: []string{domain},
		}

		der, err := x509.CreateCertificateRequest(rand.Reader, tpl, priv)
		if err != nil {
			t.Fatalf("unable to create the certificate, type:%q", blockType)
		}

		return pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})

	case "RSA PRIVATE KEY":
		return pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(priv),
		})

	case "EC PRIVATE KEY":
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("unable to generate primary key, type:%q", blockType)
		}

		der, err := x509.MarshalECPrivateKey(priv)
		if err != nil {
			t.Fatalf("unable to marshal primary key, type:%q", blockType)
		}

		return pem.EncodeToMemory(&pem.Block{
			Type:  "EC PRIVATE KEY",
			Bytes: der,
		})

	case "PRIVATE KEY":
		der, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			t.Fatalf("unable to marshal primary key, type:%q", blockType)
		}

		return pem.EncodeToMemory(&pem.Block{
			Type:  "PRIVATE KEY",
			Bytes: der,
		})

	default:
		t.Fatalf("block type no soportado, type:%q", blockType)
	}

	return nil
}

func fillCert(t *testing.T, domain string, date time.Time, deltaHours int) certs.Cert {
	t.Helper()

	cert := certs.NewCert(domain)

	if err := cert.SetCertificate(generateTestPEMByType(t, "CERTIFICATE", cert.Domain(), date, deltaHours)); err != nil {
		t.Fatalf("unable to create certifcicate to SetCertificate, err:%q", err)
	}

	if err := cert.SetIssuerCertificate(generateTestPEMByType(t, "CERTIFICATE", cert.Domain(), date, deltaHours)); err != nil {
		t.Fatalf("unable to create certifcicate to SetIssuerCertificate, err:%q", err)
	}

	if err := cert.SetPrivateKey(generateTestPEMByType(t, "PRIVATE KEY", cert.Domain(), date, deltaHours)); err != nil {
		t.Fatalf("unable to create certifcicate to SetPrivateKey, err:%q", err)
	}

	if err := cert.SetCSR(generateTestPEMByType(t, "CERTIFICATE REQUEST", cert.Domain(), date, deltaHours)); err != nil {
		t.Fatalf("unable to create certifcicate to SetCSR, err:%q", err)
	}

	return *cert
}
