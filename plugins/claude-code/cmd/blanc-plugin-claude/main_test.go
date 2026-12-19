package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRun_DescribeReportsTheProtocolAndPluginVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), []string{"describe"}, strings.NewReader(""), &out, &errOut)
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
	if code := run(context.Background(), []string{"future"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Errorf("exit code = %d", code)
	}
	if out.Len() != 0 {
		t.Errorf("output = %s", out.String())
	}
}

func TestRun_NoVerbFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), nil, strings.NewReader(""), &out, &errOut); code != 1 {
		t.Errorf("exit code = %d", code)
	}
	if !strings.Contains(errOut.String(), "no verb given") {
		t.Errorf("stderr = %s", errOut.String())
	}
}
