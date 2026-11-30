package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestReadConfig_FillsTheDefaults(t *testing.T) {
	cfg, err := readConfig(env(map[string]string{"EDGE_SECRET": "s", "BQ_PROJECT": "p"}))

	require.NoError(t, err)
	assert.Equal(t, config{
		port:       "8080",
		edgeSecret: "s",
		project:    "p",
		dataset:    "bento_reports",
		formatURL:  format.DefaultURL,
	}, cfg)
}

func TestReadConfig_NeedsTheSecretAndTheProject(t *testing.T) {
	_, err := readConfig(env(nil))

	assert.ErrorContains(t, err, "EDGE_SECRET is empty")
	assert.ErrorContains(t, err, "BQ_PROJECT is empty")
}
