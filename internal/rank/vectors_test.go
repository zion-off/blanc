package rank_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/zion-off/blanc/internal/rank"
)

var vectorsPath = filepath.Join("testdata", "vectors.json")

const vectorsFormat = 1

type vectors struct {
	Format  int           `json:"format"`
	Between []betweenCase `json:"between"`
	Spread  []spreadCase  `json:"spread"`
	Place   []placeCase   `json:"place"`
}

type betweenCase struct {
	Name  string `json:"name"`
	Lower string `json:"lower"`
	Upper string `json:"upper"`
	Want  string `json:"want,omitempty"`
	Error string `json:"error,omitempty"`
}

type spreadCase struct {
	Name  string   `json:"name"`
	Lower string   `json:"lower"`
	Upper string   `json:"upper"`
	N     int      `json:"n"`
	Want  []string `json:"want,omitempty"`
	Error string   `json:"error,omitempty"`
}

type placeCase struct {
	Name      string         `json:"name"`
	Siblings  []rank.Ranked  `json:"siblings"`
	Placement rank.Placement `json:"placement"`
	N         int            `json:"n"`
	Want      *rank.Plan     `json:"want,omitempty"`
	Error     string         `json:"error,omitempty"`
}

// TestVectors_Replay checks the file the way a port does: it decodes every
// case and compares the answer of the Go code with the recorded one.
func TestVectors_Replay(t *testing.T) {
	raw, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.Format != vectorsFormat {
		t.Fatalf("format = %d, want %d", v.Format, vectorsFormat)
	}
	for _, c := range v.Between {
		got, err := rank.Between(c.Lower, c.Upper)
		if kind := errorKind(t, err); got != c.Want || kind != c.Error {
			t.Errorf("between %q: got %q, %q; want %q, %q", c.Name, got, kind, c.Want, c.Error)
		}
	}
	for _, c := range v.Spread {
		got, err := rank.Spread(c.Lower, c.Upper, c.N)
		if kind := errorKind(t, err); kind != c.Error || (err == nil && !slices.Equal(got, c.Want)) {
			t.Errorf("spread %q: got %v, %q; want %v, %q", c.Name, got, kind, c.Want, c.Error)
		}
	}
	for _, c := range v.Place {
		got, err := rank.Place(c.Siblings, c.Placement, c.N)
		kind := errorKind(t, err)
		if kind != c.Error || (err == nil && !samePlan(got, *c.Want)) {
			t.Errorf("place %q: got %+v, %q; want %+v, %q", c.Name, got, kind, c.Want, c.Error)
		}
	}
}

func samePlan(a, b rank.Plan) bool {
	return slices.Equal(a.Ranks, b.Ranks) && slices.Equal(a.Rewrites, b.Rewrites)
}

// errorKind names an error of the rank package the way the vectors file
// does; "" means no error.
func errorKind(t *testing.T, err error) string {
	t.Helper()
	switch {
	case err == nil:
		return ""
	case errors.Is(err, rank.ErrInvalidKey):
		return "invalid_key"
	case errors.Is(err, rank.ErrOrder):
		return "order"
	case errors.Is(err, rank.ErrPlacement):
		return "placement"
	case errors.Is(err, rank.ErrAnchor):
		return "anchor"
	}
	t.Fatalf("unexpected error %v", err)
	return ""
}
