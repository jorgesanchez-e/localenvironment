package certdriver

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"testing/cryptotest"

	"crypto/rand"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	tnow          time.Time     = time.Now()
	defaultSerial int           = 1
	defaultSeed   int           = 2
	defaultOffset time.Duration = time.Hour * 24
)

type mockDriver struct {
	records      []*certs.Cert
	upsertErrors map[string]error
	revokeErrors map[string]error
}

func (mcdrv *mockDriver) Upsert(ctx context.Context, certs []*certs.Cert) error {
	for _, c := range certs {
		if err, exists := mcdrv.upsertErrors[c.Domain()]; exists {
			return err
		}
	}

	for index, c := range certs {
		for _, cert := range mcdrv.records {
			if cert.Domain() == c.Domain() {
				certs[index] = cert
			}
		}
	}

	return nil
}

func (mcdrv *mockDriver) Revoke(ctx context.Context, certs []*certs.Cert) error {
	return nil
}

type mockRepo struct {
	records    []*certs.Cert
	saveErrors map[string]error
	loadErrors map[string]error
}

func (mr *mockRepo) Save(ctx context.Context, cert *certs.Cert) error {
	if len(mr.saveErrors) > 0 {
		for domain, err := range mr.saveErrors {
			if domain == cert.Domain() {
				return err
			}
		}
	}

	mr.records = append(mr.records, cert)

	return nil
}

func (mr *mockRepo) Load(ctx context.Context, cert *certs.Cert) error {
	if len(mr.loadErrors) > 0 {
		for domain, err := range mr.loadErrors {
			if domain == cert.Domain() {
				return err
			}
		}
	}

	for _, c := range mr.records {
		if c.Domain() == cert.Domain() {
			cert = c
			break
		}
	}

	return nil
}

func (mr *mockRepo) List(ctx context.Context) ([]certs.Cert, error) {
	return nil, nil
}

func Test_New(t *testing.T) {
	testCases := []struct {
		name    string
		domains []string
		driver  certs.Driver
		repo    certs.Repository
	}{
		{
			name:    "uniq-test",
			domains: []string{"www.myawesomedomain.net"},
			driver:  &mockDriver{},
			repo:    &mockRepo{},
		},
	}

	for _, tc := range testCases {
		domains := tc.domains
		driver := tc.driver
		repo := tc.repo

		t.Run(tc.name, func(t *testing.T) {
			app := New(domains, driver, repo)

			assert.Implements(t, (*certs.Driver)(nil), app.driver)
			assert.Implements(t, (*certs.Repository)(nil), app.repo)
			assert.Equal(t, app.domains, domains)
		})
	}
}

func Test_Run(t *testing.T) {
	defaultGoRoutineWait := time.Millisecond * 200

	type testLog struct {
		level log.Level
		msg   string
	}

	testCases := []struct {
		name            string
		timeOut         time.Duration
		domains         []string
		driverBuilder   func(*testing.T, []string) *mockDriver
		repoBuilder     func(*testing.T, []string) *mockRepo
		level           log.Level
		expectedLogs    []testLog
		expectedResults func(*testing.T, []string) []*certs.Cert
	}{
		{
			name:    "successful-case",
			timeOut: defaultGoRoutineWait,
			domains: []string{
				"www.mydomain.net",
				"vpn.mydomain.net",
				"proxy.mydomain.net",
			},
			driverBuilder: func(t *testing.T, domains []string) *mockDriver {
				records := make([]*certs.Cert, len(domains))
				for index, domain := range domains {
					record := certs.NewCert(domain)

					pems := GenTestingPEMs(t, CertParams{
						CommonName: domain,
						Serial:     int64(defaultSerial),
						Seed:       int64(defaultSeed),
						NotBefore:  tnow,
						NotAfter:   tnow.Add(defaultOffset),
					})

					require.NoError(t, record.SetCertificate(pems["CERTIFICATE"]))
					require.NoError(t, record.SetPrivateKey(pems["RSA PRIVATE KEY"]))
					require.NoError(t, record.SetIssuerCertificate(pems["CERTIFICATE"]))
					require.NoError(t, record.SetCSR(pems["CERTIFICATE REQUEST"]))
					records[index] = record
				}

				return &mockDriver{
					records: records,
				}
			},
			repoBuilder: func(t *testing.T, domains []string) *mockRepo {
				return &mockRepo{}
			},
			level:        log.ErrorLevel,
			expectedLogs: []testLog{},
			expectedResults: func(t *testing.T, domains []string) []*certs.Cert {
				records := make([]*certs.Cert, len(domains))
				for index, domain := range domains {
					record := certs.NewCert(domain)

					pems := GenTestingPEMs(t, CertParams{
						CommonName: domain,
						Serial:     int64(defaultSerial),
						Seed:       int64(defaultSeed),
						NotBefore:  tnow,
						NotAfter:   tnow.Add(defaultOffset),
					})

					record.SetCertificate(pems["CERTIFICATE"])
					record.SetPrivateKey(pems["RSA PRIVATE KEY"])
					record.SetIssuerCertificate(pems["CERTIFICATE"])
					record.SetCSR(pems["CERTIFICATE REQUEST"])
					records[index] = record
				}

				return records
			},
		},
		{
			name:    "repo-load-error",
			timeOut: defaultGoRoutineWait,
			domains: []string{"www.myawesomedomain.org"},
			driverBuilder: func(t *testing.T, s []string) *mockDriver {
				return &mockDriver{}
			},
			repoBuilder: func(t *testing.T, s []string) *mockRepo {
				return &mockRepo{
					loadErrors: map[string]error{
						"www.myawesomedomain.org": errors.New("www.myawesomedomain.org"),
					},
				}
			},
			level: log.InfoLevel,
			expectedLogs: []testLog{
				{
					level: log.InfoLevel,
					msg:   "app: getting certificates",
				},
				{
					level: log.InfoLevel,
					msg:   "starting the application, number of certs to maintain:1",
				},
				{
					level: log.ErrorLevel,
					msg:   "app: unable to load cert info, domain:\"www.myawesomedomain.org\"",
				},
			},
			expectedResults: func(t *testing.T, domains []string) []*certs.Cert {
				return []*certs.Cert{certs.NewCert("www.myawesomedomain.org")}
			},
		},
		{
			name:    "upsert-error",
			timeOut: defaultGoRoutineWait,
			domains: []string{"www.mydomain.net"},
			driverBuilder: func(t *testing.T, s []string) *mockDriver {
				return &mockDriver{
					upsertErrors: map[string]error{
						"www.mydomain.net": errors.New("unable to get cert for www.mydomain.net"),
					},
				}
			},
			repoBuilder: func(t *testing.T, s []string) *mockRepo {
				return &mockRepo{}
			},
			expectedResults: func(t *testing.T, s []string) []*certs.Cert {
				return []*certs.Cert{certs.NewCert("www.mydomain.net")}
			},
			level: log.DebugLevel,
			expectedLogs: []testLog{
				{
					level: log.InfoLevel,
					msg:   "starting the application, number of certs to maintain:1",
				},
				{
					level: log.InfoLevel,
					msg:   "app: getting certificates",
				},
				{
					level: log.ErrorLevel,
					msg:   "app: driver upsert error:\"unable to get cert for www.mydomain.net\"",
				},
				{
					level: log.DebugLevel,
					msg:   "app: saved certificate for domain \"www.mydomain.net\"",
				},
			},
		},
		{
			name:    "save-error",
			timeOut: defaultGoRoutineWait,
			domains: []string{"www.mydomain.net"},
			driverBuilder: func(t *testing.T, s []string) *mockDriver {
				records := make([]*certs.Cert, 1)
				pems := GenTestingPEMs(t, CertParams{
					CommonName: "www.mydomain.net",
					Serial:     int64(defaultSerial),
					Seed:       int64(defaultSeed),
					NotBefore:  tnow,
					NotAfter:   tnow.Add(defaultOffset),
				})

				record := certs.NewCert("www.mydomain.net")
				require.NoError(t, record.SetCertificate(pems["CERTIFICATE"]))
				require.NoError(t, record.SetPrivateKey(pems["RSA PRIVATE KEY"]))
				require.NoError(t, record.SetIssuerCertificate(pems["CERTIFICATE"]))
				require.NoError(t, record.SetCSR(pems["CERTIFICATE REQUEST"]))
				records[0] = record

				return &mockDriver{
					records: records,
				}
			},
			repoBuilder: func(t *testing.T, s []string) *mockRepo {
				return &mockRepo{
					saveErrors: map[string]error{
						"www.mydomain.net": errors.New("database error"),
					},
				}
			},
			level: log.DebugLevel,
			expectedResults: func(t *testing.T, s []string) []*certs.Cert {
				return nil
			},
			expectedLogs: []testLog{
				{
					level: log.ErrorLevel,
					msg:   "app: unable to save cert for domain \"www.mydomain.net\", error:\"database error\"",
				},
			},
		},
	}

	for _, tc := range testCases {
		domains := tc.domains
		driver := tc.driverBuilder(t, domains)
		repo := tc.repoBuilder(t, domains)
		tout := tc.timeOut
		level := tc.level
		expectedLogs := tc.expectedLogs
		expectedResults := tc.expectedResults(t, domains)

		t.Run(tc.name, func(t *testing.T) {
			hook := captureLogs(t, level)

			app := New(domains, driver, repo)

			require.Implements(t, (*certs.Driver)(nil), app.driver)
			require.Implements(t, (*certs.Repository)(nil), app.repo)

			ctx, cancel := context.WithTimeout(context.Background(), tout)

			ch := app.Run(ctx)

			<-ctx.Done()
			cancel()

			<-ch

			for _, log := range expectedLogs {
				assertLogged(t, hook, log.level, log.msg)
			}

			assert.Equal(t, expectedResults, repo.records)
		})
	}
}

// UNIT TESTS HELPERS
func captureLogs(t *testing.T, level log.Level) *logtest.Hook {
	t.Helper()

	logger := log.StandardLogger()
	prevLevel, out := logger.GetLevel(), logger.Out
	hooks := logger.ReplaceHooks(make(log.LevelHooks))

	log.SetLevel(level) // the default, Info, drops Debug entries
	log.SetOutput(io.Discard)
	hook := logtest.NewGlobal()

	t.Cleanup(func() {
		logger.ReplaceHooks(hooks)
		log.SetLevel(prevLevel)
		log.SetOutput(out)
	})

	return hook
}

func assertLogged(t *testing.T, hook *logtest.Hook, level log.Level, msg string) {
	t.Helper()

	for _, e := range hook.AllEntries() {
		if e.Level == level && e.Message == msg {
			return
		}
	}
	assert.Failf(t, "log not found", "level=%s msg=%s", level, msg)
}

type CertParams struct {
	CommonName string
	Serial     int64
	Seed       int64
	NotBefore  time.Time
	NotAfter   time.Time
}

func GenTestingPEMs(t *testing.T, p CertParams) map[string][]byte {
	t.Helper()

	if p.Serial == 0 {
		p.Serial = 1
	}
	if p.NotBefore.IsZero() {
		t.Fatalf("empty not before field for cert:%q", p.CommonName)
	}
	if p.NotAfter.IsZero() {
		t.Fatalf("empty not after field for cert:%q", p.CommonName)
	}

	cryptotest.SetGlobalRandom(t, uint64(p.Seed))

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey failed for cert:%q, error:%q", p.CommonName, err)
	}

	subject := pkix.Name{CommonName: p.CommonName}

	certTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(p.Serial),
		Subject:      subject,
		NotBefore:    p.NotBefore,
		NotAfter:     p.NotAfter,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, certTemplate, certTemplate, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("x509.CreateCertificate failed for cert:%q, error:%q", p.CommonName, err)
	}

	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: subject}, key)
	if err != nil {
		t.Fatalf("x509.CreateCertificateRequest failed for cert:%q, error:%q", p.CommonName, err)
	}

	return map[string][]byte{
		"RSA PRIVATE KEY": pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		}),
		"CERTIFICATE": pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE",
			Bytes: certDER,
		}),
		"CERTIFICATE REQUEST": pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE REQUEST",
			Bytes: csrDER,
		}),
	}
}
