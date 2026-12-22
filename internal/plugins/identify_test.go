package plugins

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestIdentify(t *testing.T) {
	const declares = `{"identify":true}`
	for name, tc := range map[string]struct {
		plugins map[string][2]string
		want    string
		logged  string
	}{
		"one claim":    {plugins: map[string][2]string{"a": {declares, `{"id":"abc"}`}, "b": {declares, ""}}, want: "a:abc"},
		"no claim":     {plugins: map[string][2]string{"a": {declares, "{}"}}},
		"two claims":   {plugins: map[string][2]string{"a": {declares, `{"id":"1"}`}, "b": {declares, `{"id":"2"}`}}, logged: "more than one plugin claims it"},
		"not declared": {plugins: map[string][2]string{"a": {`{}`, `{"id":"abc"}`}}},
		"empty id":     {plugins: map[string][2]string{"a": {declares, `{"id":""}`}}, logged: "plugin call failed"},
		"two-line id":  {plugins: map[string][2]string{"a": {declares, `{"id":"a\nb"}`}}, logged: "plugin call failed"},
		"id too long":  {plugins: map[string][2]string{"a": {declares, `{"id":"` + strings.Repeat("x", 100) + `"}`}}, logged: "plugin call failed"},
		"not JSON":     {plugins: map[string][2]string{"a": {declares, "nope"}}, logged: "plugin call failed"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			exec := &fakeExecutor{reply: func(_ context.Context, path string, args []string, _ []byte) (fakeReply, error) {
				answers := tc.plugins[strings.TrimPrefix(filepath.Base(path), ProgramPrefix)]
				if args[0] == "describe" {
					return fakeReply{stdout: answers[0]}, nil
				}
				return fakeReply{stdout: answers[1]}, nil
			}}
			var specs []Spec
			for plugin := range tc.plugins {
				specs = append(specs, Spec{Name: plugin})
			}
			log, logs := newLog()
			set := newSet(specs, Settings{}, log, exec, foundAt(dir))
			defer set.Close()
			author, ok := NewIdentifier(set).Identify(context.Background())
			if author.String() != tc.want || ok != (tc.want != "") {
				t.Errorf("Identify = %q, %v", author, ok)
			}
			if !strings.Contains(logs.String(), tc.logged) {
				t.Errorf("log lacks %q:\n%s", tc.logged, logs)
			}
			for _, call := range exec.recorded() {
				if call.args[0] == "identify" && name == "not declared" {
					t.Error("a plugin that does not declare identify was asked")
				}
			}
		})
	}
}
