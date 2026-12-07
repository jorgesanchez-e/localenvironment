package acme

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_String(t *testing.T) {
	impDriver := implementedDriver(0)
	if impDriver.String() != "AWS" {
		t.Errorf("expected 'AWS', got '%s'", impDriver.String())
	}
}

func Test_implementations(t *testing.T) {
	testCases := []struct {
		name           string
		config         acmeConfig
		expectedResult []implementedDriver
	}{
		{
			name: "AWS implementation",
			config: acmeConfig{
				AWSBackend: []*awsBackEnd{{AWS: struct{}{}}},
			},
			expectedResult: []implementedDriver{awsDriver},
		},
		{
			name:           "No implementation",
			config:         acmeConfig{},
			expectedResult: []implementedDriver{},
		},
	}

	for _, tc := range testCases {
		config := tc.config
		expectedResult := tc.expectedResult
		t.Run(tc.name, func(t *testing.T) {
			configImplementations := config.implementations()

			assert.Equal(t, expectedResult, configImplementations)
		})
	}
}
