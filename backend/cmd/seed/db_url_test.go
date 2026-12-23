package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunDump_RequiresDBURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dump.json")
	require.ErrorContains(t, runDump("", path), "--db-url is required")
	_, err := os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestRunImport_RequiresDBURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dump.json")
	data, err := json.Marshal(DumpFile{Version: 1})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	require.ErrorContains(t, runImport("", path), "--db-url is required")
}
