package aws

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-acme/lego/v5/certcrypto"
	"github.com/go-acme/lego/v5/certificate"
	"github.com/go-acme/lego/v5/registration"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newFakeACMEServer(t *testing.T, directoryStatus int) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("GET /directory", func(w http.ResponseWriter, r *http.Request) {
		if directoryStatus != http.StatusOK {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(directoryStatus)
			w.Write([]byte(`{"type":"urn:ietf:params:acme:error:serverInternal","detail":"down"}`))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"newNonce":   "` + srv.URL + `/nonce",
			"newAccount": "` + srv.URL + `/account",
			"newOrder":   "` + srv.URL + `/order",
			"revokeCert": "` + srv.URL + `/revoke",
			"keyChange":  "` + srv.URL + `/key"}`))
	})

	mux.HandleFunc("/nonce", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Replay-Nonce", "nonce-1")
	})

	mux.HandleFunc("POST /account", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.Header().Set("Replay-Nonce", "nonce-2")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"type":"urn:ietf:params:acme:error:malformed","detail":"rejected by fake CA"}`))
	})

	// Any other request means lego did something these tests do not expect.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
	})

	return srv
}

func newTestLegoClient(t *testing.T, directoryStatus int) (acmeClient, error) {
	t.Helper()

	srv := newFakeACMEServer(t, directoryStatus)

	prevProd, prevStaging, prevHTTP := caDirProduction, caDirStaging, legoHTTPClient
	caDirProduction, caDirStaging = srv.URL+"/directory", srv.URL+"/directory"
	// srv.Client() trusts the server's self-signed test certificate.
	legoHTTPClient = srv.Client()
	t.Cleanup(func() {
		caDirProduction, caDirStaging, legoHTTPClient = prevProd, prevStaging, prevHTTP
	})

	key, err := certcrypto.GeneratePrivateKey(certcrypto.EC256)
	require.NoError(t, err)

	return legoClientBuilder(&acmeUser{Email: "admin@example.com", key: key})()
}

func Test_legoClientBuilder(t *testing.T) {
	testCases := []struct {
		name            string
		directoryStatus int
		expectedError   error
	}{
		{
			name:            "client-created",
			directoryStatus: http.StatusOK,
		},
		{
			name:            "directory-unavailable",
			directoryStatus: http.StatusInternalServerError,
			expectedError:   ErrAcmeLegoClient,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := newTestLegoClient(t, tc.directoryStatus)

			if tc.expectedError != nil {
				assert.ErrorIs(t, err, tc.expectedError)
				assert.Nil(t, client)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, client)
		})
	}
}

type noopProvider struct{}

func (noopProvider) Present(context.Context, string, string, string) error { return nil }
func (noopProvider) CleanUp(context.Context, string, string, string) error { return nil }

func Test_legoClient_methods(t *testing.T) {
	client, err := newTestLegoClient(t, http.StatusOK)
	require.NoError(t, err)

	ctx := context.Background()

	t.Run("set-dns01-provider", func(t *testing.T) {
		assert.NoError(t, client.SetDNS01Provider(noopProvider{}))
	})

	t.Run("register-rejected-by-ca", func(t *testing.T) {
		_, err := client.Register(ctx, registration.RegisterOptions{TermsOfServiceAgreed: true})
		assert.ErrorContains(t, err, "rejected by fake CA")
	})

	t.Run("obtain-without-domains", func(t *testing.T) {
		_, err := client.Obtain(ctx, certificate.ObtainRequest{})
		assert.ErrorContains(t, err, "no domains")
	})

	t.Run("renew-without-certificate", func(t *testing.T) {
		_, err := client.Renew(ctx, certificate.Resource{}, nil)
		assert.Error(t, err)
	})
}
