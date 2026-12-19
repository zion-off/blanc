package testsupport

import (
	"os"
	"path/filepath"
	"testing"
)

func InstallPlugin(t testing.TB, dir, name, script string) string {
	t.Helper()
	path := filepath.Join(dir, "blanc-plugin-"+name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

const ReportingPlugin = `#!/bin/sh
wait_for() { while [ ! -e "$RELEASE/$1" ]; do sleep 0.01; done; }
case "$1" in
describe) echo '{"progress":"describing"}'; echo '{"check":["item.updated"]}' ;;
suggest|actions|run|check)
  echo "{\"progress\":\"$1 one\"}"; wait_for "$1 one"
  echo "{\"progress\":\"$1 two\"}"; wait_for "$1 two"
  case "$1" in
  suggest) echo '{"suggestions":[{"id":"abc"}]}' ;;
  actions) echo '{"actions":[{"id":"go","label":"Go"}]}' ;;
  run) echo '{"message":"Ran"}' ;;
  esac ;;
esac
`

const CheckingPlugin = `#!/bin/sh
payload=$(cat)
name=$(basename "$0")
answer=$(printenv "ANSWER_$(echo "${name#blanc-plugin-}" | tr 'a-z-' 'A-Z_')")
case "$1" in
describe) echo '{"check":["item.updated"]}' ;;
check)
  echo '{"progress":"Looking up session abc"}'
  case "$answer" in
  refuse) echo '{"refuse":"Session abc has ended"}' ;;
  refuse-2) case "$payload" in *'"item":{"id":2,'*) echo '{"refuse":"Session abc has ended"}' ;; esac ;;
  fail) echo 'session store locked' >&2; exit 1 ;;
  hang) sleep 30 ;;
  esac ;;
esac
`
