package sqlite

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"path"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/jorgesanchez-e/localenvironment/apps/acme/internal/domain/certs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const filePath string = "test.db"

var tnow = time.Now().UTC()

func TestSetValues(t *testing.T) {
	tnow := time.Now().UTC()
	testCases := []struct {
		testName             string
		loaded               func(t *testing.T, domain string) certificate
		expectedErrorContain string
	}{
		{
			testName: "successfull-test",
			loaded: func(t *testing.T, domain string) certificate {
				cert := certificate{}
				cert.Domain = domain
				cert.Certificate = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.PK = generateTestPEMByType(t, "PRIVATE KEY", domain)
				cert.Issuer = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.CSR = generateTestPEMByType(t, "CERTIFICATE REQUEST", domain)
				cert.UpdateAt = tnow
				return cert
			},
		},
		{
			testName: "cert-error-test",
			loaded: func(t *testing.T, domain string) certificate {
				cert := certificate{}
				cert.Domain = domain
				cert.Certificate = generateTestPEMByType(t, "PRIVATE KEY", domain)
				cert.PK = generateTestPEMByType(t, "PRIVATE KEY", domain)
				cert.Issuer = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.CSR = generateTestPEMByType(t, "CERTIFICATE REQUEST", domain)
				cert.UpdateAt = tnow
				return cert
			},
			expectedErrorContain: "sqlite: unable to set the certificate data, domain: \"mydomain.io\", invalid certificate",
		},
		{
			testName: "private-key-error-test",
			loaded: func(t *testing.T, domain string) certificate {
				cert := certificate{}
				cert.Domain = domain
				cert.Certificate = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.PK = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.UpdateAt = tnow
				return cert
			},
			expectedErrorContain: "sqlite: unable to set the pk data, domain: \"mydomain.io\", invalid private key",
		},
		{
			testName: "issuer-error-test",
			loaded: func(t *testing.T, domain string) certificate {
				cert := certificate{}
				cert.Domain = domain
				cert.Certificate = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.PK = generateTestPEMByType(t, "PRIVATE KEY", domain)
				cert.Issuer = generateTestPEMByType(t, "PRIVATE KEY", domain)
				cert.UpdateAt = tnow
				return cert
			},
			expectedErrorContain: "sqlite: unable to set the issuer data, domain: \"mydomain.io\", invalid certificate",
		},
		{
			testName: "invalid-csr-test",
			loaded: func(t *testing.T, domain string) certificate {
				cert := certificate{}
				cert.Domain = domain
				cert.Certificate = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.PK = generateTestPEMByType(t, "PRIVATE KEY", domain)
				cert.Issuer = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.CSR = generateTestPEMByType(t, "CERTIFICATE", domain)
				cert.UpdateAt = tnow
				return cert
			},
			expectedErrorContain: "sqlite: unable to set the csr data, domain: \"mydomain.io\", invalid PEM format",
		},
	}

	for _, tc := range testCases {
		loaded := tc.loaded(t, "mydomain.io")
		expectedError := tc.expectedErrorContain

		t.Run(tc.testName, func(t *testing.T) {
			result := new(certs.Cert)
			err := setValues(loaded, result)
			if err == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, expectedError)
			}
		})
	}
}

func TestOperations(t *testing.T) {
	t.Run("save-error", func(t *testing.T) {
		dir := t.TempDir()
		fullpath := path.Join(dir, filePath)

		ctx := context.Background()
		driver, err := New(ctx, fullpath)
		defer func() {
			driver.db.Close()
		}()
		assert.NoError(t, err)
		assert.NotNil(t, driver)

		input := certs.NewCert("mydomain.io")
		assert.NoError(t, fillCert(t, input))

		ctxCanceled, cancel := context.WithCancel(ctx)
		cancel()

		err = driver.Save(ctxCanceled, input)
		assert.ErrorContains(t, err, "sqlite: unable to save certificate, domain: \"mydomain.io\": context canceled")
	})

	t.Run("load-empty", func(t *testing.T) {
		dir := t.TempDir()
		fullpath := path.Join(dir, filePath)

		ctx := context.Background()
		driver, err := New(ctx, fullpath)
		defer func() {
			driver.db.Close()
		}()
		assert.NoError(t, err)
		assert.NotNil(t, driver)

		output := certs.NewCert("mydomain.io")
		err = driver.Load(ctx, output)
		assert.NoError(t, err)
	})

	t.Run("load-error", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		fullpath := path.Join(dir, filePath)

		ctx := context.Background()
		driver, err := New(ctx, fullpath)
		defer func() {
			driver.db.Close()
		}()
		assert.NoError(t, err)
		assert.NotNil(t, driver)

		ctxCanceled, cancel := context.WithCancel(ctx)
		cancel()

		output := certs.NewCert("mydomain.io")
		err = driver.Load(ctxCanceled, output)
		assert.ErrorContains(t, err, "sqlite: unable to retrieve certification info, domain: \"mydomain.io\", context canceled")
	})

	t.Run("save-and-load-successfull", func(t *testing.T) {
		dir := t.TempDir()
		fullpath := path.Join(dir, filePath)

		ctx := context.Background()
		driver, err := New(ctx, fullpath)
		defer func() {
			driver.db.Close()
		}()
		assert.NoError(t, err)
		assert.NotNil(t, driver)

		input := certs.NewCert("mydomain.io")
		assert.NoError(t, fillCert(t, input))

		err = driver.Save(ctx, input)
		assert.NoError(t, err)

		output := certs.NewCert("mydomain.io")
		err = driver.Load(ctx, output)
		assert.NoError(t, err)

		assert.Equal(t, output.Domain(), input.Domain())
		assert.Equal(t, output.Certificate(), input.Certificate())
		assert.Equal(t, output.PrivateKey(), input.PrivateKey())
		assert.Equal(t, output.Issuer(), input.Issuer())
		assert.Equal(t, output.CSR(), input.CSR())
	})
}

func Test_translate(t *testing.T) {
	testCases := []struct {
		name          string
		cert          certificate
		expectedCert  certs.Cert
		expectedError error
	}{
		{
			name:          "empty-domain",
			cert:          certificate{},
			expectedError: fmt.Errorf("sqlite: unable to translate certificate"),
		},
		{
			name: "invalid-cert",
			cert: certificate{
				Domain:      "mydomain.io",
				Certificate: generateTestPEMByType(t, "PRIVATE KEY", "mydomain.io"),
			},
			expectedError: fmt.Errorf("sqlite: unable to set certificate in translation for domain:%q", "mydomain.io"),
		},
		{
			name: "invalid-pk",
			cert: certificate{
				Domain:      "mydomain.io",
				Certificate: generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
				PK:          generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
			},
			expectedError: fmt.Errorf("sqlite: unable to set private key in translation for domain:%q", "mydomain.io"),
		},
		{
			name: "invalid-issuer",
			cert: certificate{
				Domain:      "mydomain.io",
				Certificate: generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
				PK:          generateTestPEMByType(t, "PRIVATE KEY", "mydomain.io"),
				Issuer:      generateTestPEMByType(t, "PRIVATE KEY", "mydomain.io"),
			},
			expectedError: fmt.Errorf("sqlite: unable to set issuer in translation for domain:%q", "mydomain.io"),
		},
		{
			name: "invalid-csr",
			cert: certificate{
				Domain:      "mydomain.io",
				Certificate: generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
				PK:          generateTestPEMByType(t, "PRIVATE KEY", "mydomain.io"),
				Issuer:      generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
				CSR:         generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
			},
			expectedError: fmt.Errorf("sqlite: unable to set csr in translation for domain:%q", "mydomain.io"),
		},
		{
			name: "valid-cert",
			cert: certificate{
				Domain:      "mydomain.io",
				Certificate: generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
				PK:          generateTestPEMByType(t, "PRIVATE KEY", "mydomain.io"),
				Issuer:      generateTestPEMByType(t, "CERTIFICATE", "mydomain.io"),
				CSR:         generateTestPEMByType(t, "CERTIFICATE REQUEST", "mydomain.io"),
			},
			expectedCert: func() certs.Cert {
				c := certs.NewCert("mydomain.io")
				require.NoError(t, c.SetCertificate(generateTestPEMByType(t, "CERTIFICATE", "mydomain.io")))
				require.NoError(t, c.SetPrivateKey(generateTestPEMByType(t, "PRIVATE KEY", "mydomain.io")))
				require.NoError(t, c.SetIssuerCertificate(generateTestPEMByType(t, "CERTIFICATE", "mydomain.io")))
				require.NoError(t, c.SetCSR(generateTestPEMByType(t, "CERTIFICATE REQUEST", "mydomain.io")))
				return *c
			}(),
		},
	}

	for _, tc := range testCases {
		c := tc.cert
		expectedCert := tc.expectedCert
		expectedError := tc.expectedError
		t.Run(tc.name, func(t *testing.T) {
			c, err := c.translate()
			if expectedError == nil {
				assert.NoError(t, err)
				assert.Equal(t, c, expectedCert)
			} else {
				assert.ErrorContains(t, err, expectedError.Error())
			}
		})
	}
}

func TestList(t *testing.T) {
	testCases := []struct {
		name           string
		buildDriver    func(t *testing.T) *Driver
		expectedResult []certs.Cert
		excpectedError error
	}{
		{
			name: "list-success",
			buildDriver: func(t *testing.T) *Driver {
				dir := t.TempDir()
				fullpath := path.Join(dir, filePath)

				ctx := context.Background()
				driver, err := New(ctx, fullpath)
				require.NoError(t, err)

				cert1 := certs.NewCert("mydomain.io")
				require.NoError(t, fillCert(t, cert1))
				require.NoError(t, driver.Save(ctx, cert1))

				cert2 := certs.NewCert("mydomain2.io")
				require.NoError(t, fillCert(t, cert2))
				require.NoError(t, driver.Save(ctx, cert2))

				return driver
			},
			expectedResult: func(t *testing.T) []certs.Cert {
				cert1 := certs.NewCert("mydomain.io")
				require.NoError(t, fillCert(t, cert1))

				cert2 := certs.NewCert("mydomain2.io")
				require.NoError(t, fillCert(t, cert2))

				return []certs.Cert{*cert1, *cert2}
			}(t),
			excpectedError: nil,
		},
		{
			name: "list-no-rows",
			buildDriver: func(t *testing.T) *Driver {
				dir := t.TempDir()
				fullpath := path.Join(dir, filePath)

				ctx := context.Background()
				driver, err := New(ctx, fullpath)
				require.NoError(t, err)

				return driver
			},
			expectedResult: []certs.Cert{},
			excpectedError: nil,
		},
		{
			name: "list-query-error",
			buildDriver: func(t *testing.T) *Driver {
				dir := t.TempDir()
				fullpath := path.Join(dir, filePath)

				ctx := context.Background()
				driver, err := New(ctx, fullpath)
				require.NoError(t, err)

				_, err = driver.db.Exec("drop table certs")
				require.NoError(t, err)

				return driver
			},
			expectedResult: nil,
			excpectedError: fmt.Errorf("sqlite: unable to list certificates, error:\"SQL logic error: no such table: certs (1)\""),
		},
		{
			name: "list-translate-error",
			buildDriver: func(t *testing.T) *Driver {
				dir := t.TempDir()
				fullpath := path.Join(dir, filePath)

				ctx := context.Background()
				driver, err := New(ctx, fullpath)
				require.NoError(t, err)

				c := certs.NewCert("mydomain.io")
				require.NoError(t, c.SetCertificate(generateTestPEMByType(t, "CERTIFICATE", c.Domain())))
				require.NoError(t, c.SetPrivateKey(generateTestPEMByType(t, "PRIVATE KEY", c.Domain())))
				require.NoError(t, c.SetIssuerCertificate(generateTestPEMByType(t, "CERTIFICATE", c.Domain())))
				require.NoError(t, c.SetCSR(generateTestPEMByType(t, "CERTIFICATE REQUEST", c.Domain())))

				_, err = driver.db.Exec("INSERT INTO certs (domain, certificate, private_key, issuer_certificate, csr, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
					c.Domain(),
					c.Certificate(),
					c.PrivateKey(),
					c.Issuer(),
					[]byte("invalid-csr"),
					tnow,
				)
				require.NoError(t, err)

				return driver
			},
			expectedResult: nil,
			excpectedError: fmt.Errorf("sqlite: unable to set csr in translation for domain:%q", "mydomain.io"),
		},
		{
			name: "list-rows-error",
			buildDriver: func(t *testing.T) *Driver {
				dir := t.TempDir()
				fullpath := path.Join(dir, filePath)

				ctx := context.Background()
				driver, err := New(ctx, fullpath)
				require.NoError(t, err)

				// Two valid certs: the first row must scan and translate fine.
				for _, domain := range []string{"a.io", "b.io"} {
					c := certs.NewCert(domain)
					require.NoError(t, fillCert(t, c))
					require.NoError(t, driver.Save(ctx, c))
				}

				// Replace the table with a view that fails at runtime on the 2nd row.
				_, err = driver.db.Exec(`ALTER TABLE certs RENAME TO certs_data`)
				require.NoError(t, err)

				_, err = driver.db.Exec(`
			CREATE VIEW certs AS
			SELECT domain, certificate, private_key, issuer_certificate,
			       CASE WHEN domain = 'b.io'
			            THEN abs(-9223372036854775807 - 1) -- integer overflow
			            ELSE csr END AS csr
			FROM certs_data`)
				require.NoError(t, err)

				return driver
			},
			expectedResult: nil,
			excpectedError: fmt.Errorf("sqlite: unable to iterate over certificates"),
		},
	}

	for _, tc := range testCases {
		expectedError := tc.excpectedError
		expectedResult := tc.expectedResult

		t.Run(tc.name, func(t *testing.T) {
			driver := tc.buildDriver(t)
			defer driver.db.Close()

			ctx := context.Background()
			certs, err := driver.List(ctx)

			if expectedError == nil {
				assert.NoError(t, err)
				assert.Equal(t, certs, expectedResult)
			} else {
				assert.ErrorContains(t, err, expectedError.Error())
			}
		})
	}
}

func generateTestPEMByType(t *testing.T, blockType string, domain string) []byte {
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
			NotBefore:    tnow.Add(-time.Hour),
			NotAfter:     tnow.Add(time.Hour),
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

func fillCert(t *testing.T, cert *certs.Cert) error {
	t.Helper()

	if err := cert.SetCertificate(generateTestPEMByType(t, "CERTIFICATE", cert.Domain())); err != nil {
		return err
	}

	if err := cert.SetIssuerCertificate(generateTestPEMByType(t, "CERTIFICATE", cert.Domain())); err != nil {
		return err
	}

	if err := cert.SetPrivateKey(generateTestPEMByType(t, "PRIVATE KEY", cert.Domain())); err != nil {
		return err
	}

	if err := cert.SetCSR(generateTestPEMByType(t, "CERTIFICATE REQUEST", cert.Domain())); err != nil {
		return err
	}

	return nil
}
