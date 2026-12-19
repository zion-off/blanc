package plugins

import (
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"
)

type recordedReports struct {
	mu      sync.Mutex
	texts   []string
	dropped int
	arrived chan string
}

func newRecordedReports() *recordedReports { return &recordedReports{arrived: make(chan string, 16)} }

func (r *recordedReports) report(text string) {
	r.mu.Lock()
	r.texts = append(r.texts, text)
	r.mu.Unlock()
	r.arrived <- text
}

func (r *recordedReports) drop(json.RawMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dropped++
}

func (r *recordedReports) seen() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.texts), r.dropped
}

func writeInChunks(o *output, text string) {
	for chunk := range slices.Chunk([]byte(text), 3) {
		o.Write(chunk)
	}
}

func TestOutput_SplitsReportsFromTheResult(t *testing.T) {
	cases := []struct {
		name    string
		stdout  string
		result  string
		reports []string
		dropped int
		err     string
	}{
		{name: "nothing", stdout: ""},
		{name: "only white space", stdout: " \n\t\n"},
		{name: "a result", stdout: `{"message":"Sent"}`, result: `{"message":"Sent"}`},
		{name: "a pretty-printed result", stdout: "{\n  \"message\": \"Sent\"\n}\n", result: `{"message":"Sent"}`},
		{name: "reports then a result", stdout: "{\"progress\":\"one\"}\n{\"progress\":\" two \"}\n{\"message\":\"Sent\"}\n", result: `{"message":"Sent"}`, reports: []string{"one", "two"}},
		{name: "reports and no result", stdout: "{\"progress\":\"one\"}\n", reports: []string{"one"}},
		{name: "a value after the result", stdout: "{\"message\":\"Sent\"}\n{\"message\":\"again\"}\n", err: "output continues after the result"},
		{name: "a report after the result", stdout: "{\"message\":\"Sent\"}\n{\"progress\":\"late\"}\n", err: "output continues after the result"},
		{name: "a report of two lines", stdout: `{"progress":"one\ntwo"}`, dropped: 1},
		{name: "an empty report", stdout: `{"progress":" "}`, dropped: 1},
		{name: "a report that is not text", stdout: `{"progress":3}`, dropped: 1},
		{name: "progress beside another key", stdout: `{"progress":"one","message":"Sent"}`, result: `{"progress":"one","message":"Sent"}`},
		{name: "not JSON", stdout: "{\"progress\":\"one\"}\nhello\n", reports: []string{"one"}, err: "output is not valid JSON (offset 20)"},
		{name: "cut inside a value", stdout: `{"message":`, err: "output is not valid JSON (it ends inside a value)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reports := newRecordedReports()
			o := newOutput(stdoutLimit, reports)
			writeInChunks(o, tc.stdout)
			result, err := o.close()
			got := ""
			if err != nil {
				got = describeOutputError(err)
			}
			if got != tc.err {
				t.Fatalf("error = %q, want %q", got, tc.err)
			}
			if kept := compact(t, result); kept != tc.result {
				t.Errorf("result = %q, want %q", kept, tc.result)
			}
			texts, dropped := reports.seen()
			if !slices.Equal(texts, tc.reports) || dropped != tc.dropped {
				t.Errorf("reports = %q with %d dropped, want %q with %d dropped", texts, dropped, tc.reports, tc.dropped)
			}
		})
	}
}

func TestOutput_PassesEachReportOnBeforeTheRestArrives(t *testing.T) {
	reports := newRecordedReports()
	o := newOutput(stdoutLimit, reports)
	for _, text := range []string{"one", "two"} {
		o.Write([]byte(`{"progress":"` + text + `"}` + "\n"))
		select {
		case got := <-reports.arrived:
			if got != text {
				t.Fatalf("report = %q, want %q", got, text)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("report %q did not arrive until more output came", text)
		}
	}
	o.Write([]byte(`{"message":"Sent"}`))
	if result, err := o.close(); err != nil || string(result) != `{"message":"Sent"}` {
		t.Fatalf("result = %q, %v", result, err)
	}
}

func TestOutput_KeepsOnlyTheLimitAndAcceptsEveryWrite(t *testing.T) {
	o := newOutput(10, newRecordedReports())
	for _, chunk := range []string{`{"a":`, `"bcdefgh"}`} {
		if n, err := o.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("Write(%q) = %d, %v; a full output must still report the whole write", chunk, n, err)
		}
	}
	if _, err := o.close(); !o.cut || err == nil {
		t.Fatalf("cut = %v, error = %v; ten bytes of a longer value must be cut and fail to decode", o.cut, err)
	}
}

func TestOutput_FilledExactlyIsNotCut(t *testing.T) {
	o := newOutput(len(`{"a":1}`), newRecordedReports())
	o.Write([]byte(`{"a":1}`))
	if result, err := o.close(); o.cut || err != nil || string(result) != `{"a":1}` {
		t.Fatalf("cut = %v, result = %q, %v", o.cut, result, err)
	}
}

func TestClipped_CutsLongTextAtTheLimit(t *testing.T) {
	for _, c := range []struct {
		name, text, want string
	}{
		{"shorter than the limit", "abc", "abc"},
		{"at the limit", "abcde", "abcde"},
		{"longer than the limit", "abcdef", "abcde…"},
		{"letters of several bytes", "ÉÉÉÉÉÉ", "ÉÉÉÉÉ…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := clipped(c.text, 5); got != c.want {
				t.Errorf("clipped(%q, 5) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}
