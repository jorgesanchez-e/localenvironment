package http

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"

	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockRepository struct {
	crs []certs.Cert
	err error
}

func (mr *mockRepository) Load(ctx context.Context, cert *certs.Cert) error {
	return nil
}

func (mr *mockRepository) List(ctx context.Context) ([]certs.Cert, error) {
	if mr.err != nil {
		return nil, mr.err
	}

	return mr.crs, nil
}

func Test_New(t *testing.T) {
	testCases := []struct {
		name                    string
		server                  *Server
		expectedReadTimeOut     time.Duration
		expectedWriteTimeOut    time.Duration
		expectedShutDownTimeOut time.Duration
	}{
		{
			name:                    "default-times",
			server:                  New(&mockRepository{}),
			expectedReadTimeOut:     5 * time.Second,
			expectedWriteTimeOut:    5 * time.Second,
			expectedShutDownTimeOut: 3 * time.Second,
		},
		{
			name: "custom-times",
			server: New(&mockRepository{}).
				WithReadTimeOut(1 * time.Second).
				WithWriteTimeOut(2 * time.Second).
				WithShutDownTimeOut(3 * time.Second),
			expectedReadTimeOut:     1 * time.Second,
			expectedWriteTimeOut:    2 * time.Second,
			expectedShutDownTimeOut: 3 * time.Second,
		},
	}

	for _, tc := range testCases {
		server := tc.server

		expectedReadTimeOut := tc.expectedReadTimeOut
		expectedWriteTimeOut := tc.expectedWriteTimeOut
		expectedShutDownTimeOut := tc.expectedShutDownTimeOut

		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, expectedReadTimeOut, server.httpServer.ReadTimeout)
			assert.Equal(t, expectedWriteTimeOut, server.httpServer.WriteTimeout)
			assert.Equal(t, expectedShutDownTimeOut, server.shutDownTimeOut)
		})
	}
}

func TestListEndpoint(t *testing.T) {
	tnow := time.Now()

	testCases := []struct {
		name             string
		server           *Server
		httpMethod       string
		path             string
		expectedHTTPCode int
		expectedResponse string
	}{
		{
			name: "success-case",
			server: func() *Server {
				domain := "www.myawesomedomain.net"

				nCertData := newTestingCertData(t, CertParams{
					CommonName: domain,
					Serial:     1,
					Seed:       2,
					NotBefore:  tnow.Add(-48 * time.Hour),
					NotAfter:   tnow.Add(-24 * time.Hour),
				})

				nCert := certs.NewCert(domain)
				require.NoError(t, nCert.SetCertificate(nCertData["CERTIFICATE"]))
				require.NoError(t, nCert.SetPrivateKey(nCertData["RSA PRIVATE KEY"]))
				require.NoError(t, nCert.SetCSR(nCertData["CERTIFICATE REQUEST"]))
				require.NoError(t, nCert.SetIssuerCertificate(nCertData["CERTIFICATE"]))

				return New(&mockRepository{
					err: nil,
					crs: []certs.Cert{*nCert},
				})
			}(),
			httpMethod:       http.MethodGet,
			path:             "/api/v1/certificates",
			expectedHTTPCode: http.StatusOK,
			expectedResponse: fmt.Sprintf(
				"{\"certificate_list\":[{\"domain\":\"www.myawesomedomain.net\",\"not_after\":\"%s\",\"not_before\":\"%s\"}]}",
				tnow.Add(-24*time.Hour).UTC().Format(time.RFC3339),
				tnow.Add(-48*time.Hour).UTC().Format(time.RFC3339),
			),
		},
		{
			name: "list-error",
			server: func() *Server {
				return New(&mockRepository{
					err: errors.New("some database error"),
				})
			}(),
			path:             "/api/v1/certificates",
			httpMethod:       http.MethodGet,
			expectedHTTPCode: http.StatusInternalServerError,
			expectedResponse: `{"error":"internal error"}`,
		},
		{
			name: "empty-repository",
			server: func() *Server {
				return New(&mockRepository{
					err: nil,
					crs: []certs.Cert{},
				})
			}(),
			httpMethod:       http.MethodGet,
			path:             "/api/v1/certificates",
			expectedHTTPCode: http.StatusNotFound,
			expectedResponse: `{"error":"none"}`,
		},
		{
			name: "noafter-error",
			server: func() *Server {
				domain := "www.myawesomedomain.net"

				nCertData := newTestingCertData(t, CertParams{
					CommonName: domain,
					Serial:     1,
					Seed:       2,
					NotBefore:  tnow.Add(-48 * time.Hour),
				})

				nCert := certs.NewCert(domain)
				require.NoError(t, nCert.SetCertificate(nCertData["CERTIFICATE"]))
				require.NoError(t, nCert.SetPrivateKey(nCertData["RSA PRIVATE KEY"]))
				require.NoError(t, nCert.SetCSR(nCertData["CERTIFICATE REQUEST"]))
				require.NoError(t, nCert.SetIssuerCertificate(nCertData["CERTIFICATE"]))

				return New(&mockRepository{
					err: nil,
					crs: []certs.Cert{*nCert},
				})
			}(),
			httpMethod:       http.MethodGet,
			path:             "/api/v1/certificates",
			expectedHTTPCode: http.StatusInternalServerError,
			expectedResponse: `{"error":"internal error"}`,
		},
		{
			name: "nobeforer-error",
			server: func() *Server {
				domain := "www.myawesomedomain.net"

				nCertData := newTestingCertData(t, CertParams{
					CommonName: domain,
					Serial:     1,
					Seed:       2,
					NotAfter:   tnow.Add(-24 * time.Hour),
				})

				nCert := certs.NewCert(domain)
				require.NoError(t, nCert.SetCertificate(nCertData["CERTIFICATE"]))
				require.NoError(t, nCert.SetPrivateKey(nCertData["RSA PRIVATE KEY"]))
				require.NoError(t, nCert.SetCSR(nCertData["CERTIFICATE REQUEST"]))
				require.NoError(t, nCert.SetIssuerCertificate(nCertData["CERTIFICATE"]))

				return New(&mockRepository{
					err: nil,
					crs: []certs.Cert{*nCert},
				})
			}(),
			httpMethod:       http.MethodGet,
			path:             "/api/v1/certificates",
			expectedHTTPCode: http.StatusInternalServerError,
			expectedResponse: `{"error":"internal error"}`,
		},
		{
			name: "healthz ok",
			server: func() *Server {
				return New(&mockRepository{})
			}(),
			httpMethod:       http.MethodGet,
			path:             "/api/v1/healthcheck",
			expectedHTTPCode: http.StatusOK,
			expectedResponse: `{"status":"ok"}`,
		},
	}

	for _, tc := range testCases {
		expectedHTTPCode := tc.expectedHTTPCode
		expectedResponse := tc.expectedResponse
		path := tc.path
		httpMethod := tc.httpMethod

		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(httpMethod, path, nil)
			tc.server.httpServer.Handler.ServeHTTP(w, req)

			assert.Equal(t, expectedHTTPCode, w.Code)
			assert.Equal(t, expectedResponse, w.Body.String())
		})
	}
}

type CertParams struct {
	CommonName string
	Serial     int64
	Seed       int64
	NotBefore  time.Time
	NotAfter   time.Time
}

func newTestingCertData(t *testing.T, p CertParams) map[string][]byte {
	t.Helper()

	if p.Serial == 0 {
		p.Serial = 1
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

type mockListener struct {
	releaseConn chan struct{}
	isAccepting chan struct{}

	err      error
	closeErr error

	acceptOnce  sync.Once
	releaseOnce sync.Once
}

func (ml *mockListener) release() {
	ml.releaseOnce.Do(func() {
		close(ml.releaseConn)
	})
}

func (ml *mockListener) Accept() (net.Conn, error) {
	ml.acceptOnce.Do(func() { close(ml.isAccepting) })
	<-ml.releaseConn
	return nil, ml.err
}

func (ml *mockListener) Close() error {
	ml.release()
	return ml.closeErr
}

func (ml *mockListener) Addr() net.Addr {
	return nil
}

func TestRun(t *testing.T) {
	testCases := []struct {
		name         string
		level        log.Level
		repository   Repository
		logicBuilder func(context.CancelFunc) (func() net.Listener, func())
		expectedLogs []testLog
	}{
		{
			name:       "server-unexpeced-stop",
			level:      log.DebugLevel,
			repository: &mockRepository{},
			logicBuilder: func(cancel context.CancelFunc) (func() net.Listener, func()) {
				signal := make(chan struct{})
				isAccepting := make(chan struct{})

				ml := &mockListener{
					releaseConn: signal,
					isAccepting: isAccepting,
					err:         errors.New("listener-error"),
				}

				funcListener := func() net.Listener {
					return ml
				}

				funcCoordinator := func() {
					<-isAccepting
					ml.release()
				}

				return funcListener, funcCoordinator
			},
			expectedLogs: []testLog{
				{level: log.ErrorLevel, msg: `http: server stopped unexpectedly, error:"listener-error"`},
				{level: log.InfoLevel, msg: `http: trying to shutdown the server`},
				{level: log.InfoLevel, msg: `http: server stopped`},
			},
		},
		{
			name:       "main-process-canceled",
			level:      log.DebugLevel,
			repository: &mockRepository{},
			logicBuilder: func(cancel context.CancelFunc) (func() net.Listener, func()) {
				signal := make(chan struct{})
				isAccepting := make(chan struct{})

				funcListener := func() net.Listener {
					return &mockListener{
						releaseConn: signal,
						isAccepting: isAccepting,
						err:         net.ErrClosed,
					}
				}

				funcCoordinator := func() {
					<-isAccepting
					cancel()
				}

				return funcListener, funcCoordinator
			},
			expectedLogs: []testLog{
				{level: log.InfoLevel, msg: `http: main process canceled`},
				{level: log.InfoLevel, msg: `http: trying to shutdown the server`},
				{level: log.InfoLevel, msg: `http: server stopped`},
			},
		},
		{
			name:       "shutdown-error",
			level:      log.DebugLevel,
			repository: &mockRepository{},
			logicBuilder: func(cancel context.CancelFunc) (func() net.Listener, func()) {
				signal := make(chan struct{})
				isAccepting := make(chan struct{})

				funcListener := func() net.Listener {
					return &mockListener{
						isAccepting: isAccepting,
						releaseConn: signal,
						err:         net.ErrClosed,
						closeErr:    errors.New("close-error"),
					}
				}

				funcCoordinator := func() {
					<-isAccepting
					cancel()
				}

				return funcListener, funcCoordinator
			},
			expectedLogs: []testLog{
				{level: log.InfoLevel, msg: `http: main process canceled`},
				{level: log.InfoLevel, msg: `http: trying to shutdown the server`},
				{level: log.ErrorLevel, msg: `http: shutdown error:"close-error", forcing close server`},
			},
		},
	}

	for _, tc := range testCases {
		level := tc.level
		repo := tc.repository
		expectedLogs := tc.expectedLogs
		buildLogic := tc.logicBuilder

		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			hook := captureLogs(t, level)

			buildLister, coordinator := buildLogic(cancel)

			ln := buildLister()
			s := New(repo)
			ssignal := s.Run(ctx, ln)

			go coordinator()

			<-ssignal

			assertLogged(t, hook, expectedLogs)
		})
	}
}

// UNIT TESTS HELPERS
type testLog struct {
	level log.Level
	msg   string
}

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

func assertLogged(t *testing.T, hook *logtest.Hook, logs []testLog) {
	t.Helper()

	if len(hook.Entries) != len(logs) {
		assert.Failf(t, "number of logs different", "actual:%d, expected:%d", len(hook.Entries), len(logs))
	}

	for i := 0; i < len(logs); i++ {
		if hook.Entries[i].Message != logs[i].msg {
			assert.Failf(t, "log missmatch", "actual=[%s] expected=[%s]", hook.Entries[i].Message, logs[i].msg)
		}

		if hook.Entries[i].Level != logs[i].level {
			assert.Failf(t, "log level missmatch", "actual=[%s] expected=[%s]", hook.Entries[i].Level, logs[i].level)
		}
	}
}
