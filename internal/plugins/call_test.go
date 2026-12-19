package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/testsupport"
)

func TestSet_ResolvesEachProgramAndLogsTheMissingOnes(t *testing.T) {
	log, logs := newLog()
	var asked []string
	lookPath := func(program string) (string, error) {
		asked = append(asked, program)
		return foundAt("/bin/plugins")(program)
	}
	set := newSet([]Spec{{Name: "ci"}, {Name: "own", Command: "/opt/own plugin"}, {Name: "missing"}}, Settings{}, log, &fakeExecutor{}, lookPath)
	if strings.Join(asked, "|") != "blanc-plugin-ci|/opt/own plugin|blanc-plugin-missing" {
		t.Errorf("looked up %q; a command is a program name or path, never split into arguments", asked)
	}
	if set.plugins[0].path != "/bin/plugins/blanc-plugin-ci" || set.plugins[2].missing == nil {
		t.Errorf("resolved %q, missing %v", set.plugins[0].path, set.plugins[2].missing)
	}
	if lines := logs.lines("plugin not found"); len(lines) != 1 || !strings.Contains(lines[0], "plugin=missing") || !strings.Contains(lines[0], "component=plugins") {
		t.Errorf("not-found log = %q", lines)
	}
}

func TestCall_PassesVerbActionInputAndEnvironment(t *testing.T) {
	exec := &fakeExecutor{reply: func(context.Context, string, []string, []byte) (fakeReply, error) {
		return fakeReply{stdout: `{"message":"secret output"}`}, nil
	}}
	log, logs := newLog()
	settings := Settings{Env: []string{"BLANC_BACKEND=d1", "BLANC_STORE_TOKEN=tok", "BLANC_BIN=/usr/bin/blanc"}}
	p := newSet([]Spec{{Name: "ci"}}, settings, log, exec, foundAt("/p")).plugins[0]
	err := p.call(context.Background(), exchange{
		verb: "run", action: "open pr", input: map[string]string{"input": "typed secret"}, limit: time.Second,
		decode: func([]byte) ([]any, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	c := exec.recorded()[0]
	if c.path != "/p/blanc-plugin-ci" || strings.Join(c.args, "|") != "run|open pr" || string(c.stdin) != `{"input":"typed secret"}` {
		t.Errorf("call = %q %q %s", c.path, c.args, c.stdin)
	}
	want := map[string]string{"BLANC_AUTHOR": "plugin:ci", "BLANC_IN_HOOK": "1", "BLANC_BACKEND": "d1", "BLANC_STORE_TOKEN": "tok", "BLANC_BIN": "/usr/bin/blanc"}
	for key, value := range want {
		if got := envValue(c.env, key); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
	lines := logs.lines("plugin called")
	if len(lines) != 1 {
		t.Fatalf("logged %d call lines, want 1:\n%s", len(lines), logs)
	}
	for _, want := range []string{"plugin=ci", "verb=run", `action="open pr"`, "outcome=ok", "exit_code=0", "duration="} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("log line lacks %s: %s", want, lines[0])
		}
	}
	for _, secret := range []string{"typed secret", "secret output", "tok", "/usr/bin/blanc"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains %q:\n%s", secret, logs)
		}
	}
}

func TestCall_DescribeHasNoInput(t *testing.T) {
	exec := &fakeExecutor{}
	log, _ := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
	if err := p.call(context.Background(), exchange{verb: "describe", limit: time.Second}); err != nil {
		t.Fatal(err)
	}
	if c := exec.recorded()[0]; c.stdin != nil || strings.Join(c.args, "|") != "describe" {
		t.Errorf("describe call = %q with stdin %q", c.args, c.stdin)
	}
}

func TestCall_FailureIsTheFirstLineOfStandardErrorOrTheExitStatus(t *testing.T) {
	cases := []struct {
		name, stderr, want string
	}{
		{"stderr", "\n  no such ticket  \nsecond line\n", "ci: no such ticket"},
		{"silent", "", "ci: exited with status 3"},
	}
	for _, tc := range cases {
		exec := &fakeExecutor{reply: func(context.Context, string, []string, []byte) (fakeReply, error) {
			return fakeReply{stderr: tc.stderr, exitCode: 3}, &exitError{3}
		}}
		log, logs := newLog()
		p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
		err := p.call(context.Background(), exchange{verb: "run", action: "x", limit: time.Second})
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.want)
		}
		lines := logs.lines("plugin call failed")
		if len(lines) != 1 || !strings.Contains(lines[0], "outcome=failed") || !strings.Contains(lines[0], "exit_code=3") {
			t.Errorf("%s: log = %q", tc.name, lines)
		}
		if tc.stderr != "" && !strings.Contains(lines[0], `stderr="no such ticket  \nsecond line"`) {
			t.Errorf("%s: log lacks the trimmed standard error: %s", tc.name, lines[0])
		}
	}
}

type exitError struct{ code int }

func (e *exitError) Error() string { return "exit status" }

func (e *exitError) ExitCode() int { return e.code }

func TestCall_InvalidOutputIsAFailureThatDoesNotLogTheOutput(t *testing.T) {
	exec := &fakeExecutor{reply: func(context.Context, string, []string, []byte) (fakeReply, error) {
		return fakeReply{stdout: `{"message": oops-secret`}, nil
	}}
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
	err := p.call(context.Background(), exchange{verb: "run", action: "x", limit: time.Second, decode: func(out []byte) ([]any, error) {
		var v map[string]string
		return nil, json.Unmarshal(out, &v)
	}})
	if err == nil || !strings.HasPrefix(err.Error(), "ci: output is not valid JSON") {
		t.Errorf("error = %v", err)
	}
	if lines := logs.lines("plugin call failed"); len(lines) != 1 || !strings.Contains(lines[0], `outcome="invalid output"`) || strings.Contains(logs.String(), "oops") {
		t.Errorf("log = %s", logs)
	}
}

func TestProcessExecutor_RunsTheProgramWithoutAShell(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	path := writeScript(t, dir, "blanc-plugin-ci", `printf '["%s","%s","%s","%s","%s","%s",%s]' "$#" "$1" "$2" "$BLANC_AUTHOR" "$BLANC_IN_HOOK" "$INHERITED" "$(cat)"`)
	t.Setenv("BLANC_AUTHOR", "claude:abc")
	t.Setenv("INHERITED", "kept")
	log, _ := newLog()
	var out []byte
	p := newSet([]Spec{{Name: "ci", Command: path}}, Settings{}, log, processExecutor{}, func(program string) (string, error) { return program, nil }).plugins[0]
	err := p.call(context.Background(), exchange{verb: "run", action: "a; touch pwned", input: "in", limit: 5 * time.Second, decode: func(stdout []byte) ([]any, error) {
		out = stdout
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `["2","run","a; touch pwned","plugin:ci","1","kept","in"]`; string(out) != want {
		t.Errorf("plugin saw %q, want %q", out, want)
	}
	if _, err := os.Stat("pwned"); err == nil {
		os.Remove("pwned")
		t.Error("the action name went through a shell")
	}
}

func TestProcessExecutor_TimeoutKillsTheProcessGroup(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	path := writeScript(t, dir, "blanc-plugin-slow", "sleep 30 & wait\n")
	log, logs := newLog()
	p := newSet([]Spec{{Name: "slow"}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil }).plugins[0]
	started := time.Now()
	err := p.call(context.Background(), exchange{verb: "event", limit: 100 * time.Millisecond})
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("a 100ms call took %v; the sleep outlived the plugin", elapsed)
	}
	if err == nil || err.Error() != "slow: timed out after 100ms" {
		t.Errorf("error = %v", err)
	}
	if lines := logs.lines("plugin call failed"); len(lines) != 1 || !strings.Contains(lines[0], `outcome="timed out"`) || !strings.Contains(lines[0], "limit=100ms") {
		t.Errorf("log = %s", logs)
	}
}

func TestProcessExecutor_StreamsHeldOpenByAChildDoNotHoldTheCall(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	alive := filepath.Join(dir, "alive")
	path := writeScript(t, dir, "blanc-plugin-ci", `echo '{"suggestions":[{"id":"build"}]}'; (sleep 0.4; touch "`+alive+`") &`+"\n")
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil }).plugins[0]
	var out []byte
	started := time.Now()
	err := p.call(context.Background(), exchange{verb: "suggest", limit: 300 * time.Millisecond, decode: func(stdout []byte) ([]any, error) {
		out = stdout
		return nil, nil
	}})
	if elapsed := time.Since(started); elapsed >= 300*time.Millisecond {
		t.Errorf("the call took %v; a child holding the output must not hold it past the plugin's exit", elapsed)
	}
	if err != nil || !strings.Contains(string(out), `"build"`) {
		t.Errorf("call = %q, %v; the plugin exited 0, so its output counts", out, err)
	}
	if lines := logs.lines("plugin called"); len(lines) != 1 || !strings.Contains(lines[0], "outcome=ok") || !strings.Contains(lines[0], "streams_held_open=true") {
		t.Errorf("log = %s", logs)
	}
	time.Sleep(600 * time.Millisecond)
	if _, err := os.Stat(alive); err != nil {
		t.Errorf("the child the plugin left running was killed: %v", err)
	}
}

func TestProcessExecutor_ARedirectedChildKeepsRunningAfterTheCall(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	alive := filepath.Join(dir, "alive")
	path := writeScript(t, dir, "blanc-plugin-ci", `(sleep 0.4; touch "`+alive+`") >/dev/null 2>&1 &`+"\n")
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil }).plugins[0]
	started := time.Now()
	if err := p.call(context.Background(), exchange{verb: "event", limit: 5 * time.Second}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed >= 100*time.Millisecond {
		t.Errorf("the call took %v; nothing held its output", elapsed)
	}
	if strings.Contains(logs.String(), "streams_held_open") {
		t.Errorf("log = %s", logs)
	}
	time.Sleep(600 * time.Millisecond)
	if _, err := os.Stat(alive); err != nil {
		t.Errorf("the child the plugin left running was killed: %v", err)
	}
}

func TestProcessExecutor_DeadlineKillsAGroupThatHoldsTheStreams(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	alive := filepath.Join(dir, "alive")
	path := writeScript(t, dir, "blanc-plugin-ci", `(sleep 0.4; touch "`+alive+`") &`+"\n")
	log, _ := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil }).plugins[0]
	started := time.Now()
	p.call(context.Background(), exchange{verb: "event", limit: 30 * time.Millisecond})
	if elapsed := time.Since(started); elapsed >= streamGrace {
		t.Errorf("the call took %v, past its 30ms deadline", elapsed)
	}
	time.Sleep(600 * time.Millisecond)
	if _, err := os.Stat(alive); err == nil {
		t.Error("the group member holding the streams survived the call's deadline")
	}
}

func TestProcessExecutor_AKilledPluginReportsTheSignal(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	path := writeScript(t, dir, "blanc-plugin-ci", "kill -KILL $$\n")
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil }).plugins[0]
	err := p.call(context.Background(), exchange{verb: "run", action: "x", limit: 5 * time.Second})
	if err == nil || err.Error() != "ci: signal: killed" {
		t.Errorf("error = %v, want the signal rather than an exit status of -1", err)
	}
	if lines := logs.lines("plugin call failed"); len(lines) != 1 || !strings.Contains(lines[0], "outcome=failed") || !strings.Contains(lines[0], "exit_code=-1") {
		t.Errorf("log = %s", logs)
	}
}

func TestProcessExecutor_BoundsStandardOutputAndError(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	path := writeScript(t, dir, "blanc-plugin-loud", "head -c 2000000 /dev/zero; head -c 100000 /dev/zero >&2\n")
	stdout := newOutput(stdoutLimit, newRecordedReports())
	res, err := processExecutor{}.execute(context.Background(), invocation{path: path, stdout: stdout})
	if err != nil {
		t.Fatal(err)
	}
	stdout.close()
	if len(res.stderr) != stderrLimit || !stdout.cut {
		t.Errorf("kept %d bytes of stderr, cut the output %v", len(res.stderr), stdout.cut)
	}
}

func TestCall_OutputOverTheLimitIsAFailure(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	path := writeScript(t, dir, "blanc-plugin-ci", `printf '{"suggestions":['; i=0; while [ $i -lt 100000 ]; do printf '{"id":"x"},'; i=$((i+1)); done; echo '{"id":"y"}]}'`+"\n")
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil }).plugins[0]
	decoded := false
	err := p.call(context.Background(), exchange{verb: "suggest", limit: 10 * time.Second, decode: func([]byte) ([]any, error) {
		decoded = true
		return nil, nil
	}})
	if err == nil || err.Error() != "ci: output exceeds 1 MiB" || decoded {
		t.Errorf("error = %v, decoded %v", err, decoded)
	}
	if lines := logs.lines("plugin call failed"); len(lines) != 1 || !strings.Contains(lines[0], `outcome="invalid output"`) || !strings.Contains(lines[0], `error="output exceeds 1 MiB"`) {
		t.Errorf("log = %s", logs)
	}
}

func TestCall_CancelledCallerIsNotATimeout(t *testing.T) {
	exec := &fakeExecutor{reply: func(ctx context.Context, _ string, _ []string, _ []byte) (fakeReply, error) {
		<-ctx.Done()
		return fakeReply{exitCode: -1}, errors.New("signal: killed")
	}}
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.call(ctx, exchange{verb: "suggest", limit: time.Hour}); err == nil || err.Error() != "ci: cancelled" {
		t.Errorf("error = %v", err)
	}
	if lines := logs.calls("suggest"); len(lines) != 1 || !strings.Contains(lines[0], "outcome=cancelled") || !strings.Contains(lines[0], "level=INFO") {
		t.Errorf("log = %q, want the cancelled call at info level, below the warning a failure gets", lines)
	}
}

func TestCall_TheCallersDeadlineIsATimeoutLoggedAsAWarning(t *testing.T) {
	exec := &fakeExecutor{reply: func(ctx context.Context, _ string, _ []string, _ []byte) (fakeReply, error) {
		<-ctx.Done()
		return fakeReply{exitCode: -1}, errors.New("signal: killed")
	}}
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := p.call(ctx, exchange{verb: "suggest", limit: time.Hour}); err == nil || err.Error() != "ci: timed out at the caller's deadline" {
		t.Errorf("error = %v", err)
	}
	if lines := logs.calls("suggest"); len(lines) != 1 || !strings.Contains(lines[0], `outcome="timed out"`) || !strings.Contains(lines[0], "level=WARN") {
		t.Errorf("log = %q, want a timeout at warn level, not a cancel", lines)
	}
}

func TestCall_DecodesTheResultThatFollowsTheReports(t *testing.T) {
	exec := &fakeExecutor{reply: func(context.Context, string, []string, []byte) (fakeReply, error) {
		return fakeReply{stdout: "{\"progress\":\"one\"}\n{\n  \"message\": \"Sent\"\n}\n"}, nil
	}}
	log, _ := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
	var decoded []byte
	err := p.call(context.Background(), exchange{verb: "run", action: "x", limit: time.Second, decode: func(value []byte) ([]any, error) {
		decoded = value
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := compact(t, decoded), `{"message":"Sent"}`; got != want {
		t.Errorf("decoded %q, want the result after the report, %q", got, want)
	}
}

func TestCall_LogsEachReportWithThePluginVerbAndAction(t *testing.T) {
	exec := &fakeExecutor{reply: func(context.Context, string, []string, []byte) (fakeReply, error) {
		return fakeReply{stdout: "{\"progress\":\"Looking up session abc\"}\n{\"progress\":\"one\\ntwo\"}\n{\"message\":\"Sent\"}\n"}, nil
	}}
	log, logs := newLog()
	p := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p")).plugins[0]
	if err := p.call(context.Background(), exchange{verb: "run", action: "start", limit: time.Second}); err != nil {
		t.Fatal(err)
	}
	reported := logs.lines("plugin reported progress")
	if len(reported) != 1 || !strings.Contains(reported[0], "level=DEBUG") || !strings.Contains(reported[0], "plugin=ci verb=run action=start") || !strings.Contains(reported[0], `progress="Looking up session abc"`) {
		t.Errorf("reported = %q", reported)
	}
	dropped := logs.lines("plugin progress dropped: not one line of text")
	if len(dropped) != 1 || !strings.Contains(dropped[0], "level=WARN") || !strings.Contains(dropped[0], "plugin=ci verb=run action=start") || !strings.Contains(dropped[0], `value="\"one\\ntwo\""`) {
		t.Errorf("dropped = %q", dropped)
	}
}
