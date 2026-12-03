package domains

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type testConfigurator struct {
	passedKey     string
	domains2Set   []string
	skipAssigning bool
	err           error
}

func (tc *testConfigurator) Get(key string, value any) error {
	tc.passedKey = key

	if tc.err != nil {
		return tc.err
	}

	if tc.skipAssigning {
		return nil
	}

	ptr, ok := value.(*[]string)
	if !ok {
		return errors.New("unexpected value type")
	}

	*ptr = tc.domains2Set

	return nil
}

func TestNew(t *testing.T) {
	errConfig := errors.New("config error")

	tests := []struct {
		name            string
		configurator    *testConfigurator
		expectedDomains []string
		expectedErr     error
	}{
		{
			name: "returns domains from configuration",
			configurator: &testConfigurator{
				domains2Set: []string{"example.com", "foo.example.org"},
			},
			expectedDomains: []string{"example.com", "foo.example.org"},
		},
		{
			name: "returns single domain",
			configurator: &testConfigurator{
				domains2Set: []string{"example.com"},
			},
			expectedDomains: []string{"example.com"},
		},
		{
			name: "returns empty slice when configurator does not set any value",
			configurator: &testConfigurator{
				skipAssigning: true,
			},
			expectedDomains: []string{},
		},
		{
			name: "returns configurator error",
			configurator: &testConfigurator{
				err: errConfig,
			},
			expectedDomains: nil,
			expectedErr:     errConfig,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domains, err := New(tt.configurator)

			assert.Equal(t, key, tt.configurator.passedKey)
			assert.ErrorIs(t, err, tt.expectedErr)
			assert.Equal(t, tt.expectedDomains, domains)
		})
	}
}
