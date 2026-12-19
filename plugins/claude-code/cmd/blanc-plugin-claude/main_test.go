package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
)

func TestRun_DescribeReportsTheProtocolAndPluginVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), testEnv(t), []string{"describe"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, errOut.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v: %s", err, out.String())
	}
	if got["protocol_version"] != float64(1) || got["version"] != "dev" {
		t.Errorf("description = %v", got)
	}
}

func TestRun_AnUnknownVerbExitsQuietly(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), testEnv(t), []string{"future"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Errorf("exit code = %d", code)
	}
	if out.Len() != 0 {
		t.Errorf("output = %s", out.String())
	}
}

func TestRun_NoVerbFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), testEnv(t), nil, strings.NewReader(""), &out, &errOut); code != 1 {
		t.Errorf("exit code = %d", code)
	}
	if !strings.Contains(errOut.String(), "no verb given") {
		t.Errorf("stderr = %s", errOut.String())
	}
}

func testEnv(t *testing.T) config.Environment {
	t.Helper()
	root := t.TempDir()
	vars := map[string]string{"XDG_CONFIG_HOME": filepath.Join(root, "config"), "CLAUDE_CONFIG_DIR": filepath.Join(root, "claude")}
	return config.Environment{
		Getenv: func(key string) string { return vars[key] },
		Home:   func() (string, error) { return root, nil },
	}
}

func TestRun_SuggestOffersANewSessionWhenNothingIsRunning(t *testing.T) {
	var out, errOut bytes.Buffer
	in := strings.NewReader(`{"subject":{"kind":"item"},"query":""}`)
	if code := run(context.Background(), testEnv(t), []string{"suggest"}, in, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"id":"new"`) {
		t.Errorf("output = %s", out.String())
	}
}

func TestRun_AnUnknownConfigurationKeyStopsThePlugin(t *testing.T) {
	env := testEnv(t)
	dir, err := env.PluginDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[terminal]\nuze = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run(context.Background(), env, []string{"describe"}, strings.NewReader(""), &out, &errOut); code != 1 {
		t.Errorf("exit code = %d", code)
	}
	if !strings.Contains(errOut.String(), "terminal.uze") {
		t.Errorf("stderr = %s", errOut.String())
	}
}
