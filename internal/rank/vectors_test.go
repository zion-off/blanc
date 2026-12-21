package rank_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/rank"
)

var update = flag.Bool("update", false, "rewrite testdata/vectors.json from the Go code")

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

func TestVectors_UpToDate(t *testing.T) {
	want := encodeVectors(t, buildVectors(t))
	if *update {
		if err := os.WriteFile(vectorsPath, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date; run: go test ./internal/rank -run TestVectors_UpToDate -update", vectorsPath)
	}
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

// TestVectors_PlansKeepOrder checks every recorded placement against the
// properties of a placement, so a wrong answer cannot be recorded.
func TestVectors_PlansKeepOrder(t *testing.T) {
	for _, c := range buildVectors(t).Place {
		if c.Want != nil {
			t.Run(c.Name, func(t *testing.T) { checkPlan(t, c.Siblings, c.Placement, c.N, *c.Want) })
		}
	}
}

func samePlan(a, b rank.Plan) bool {
	return slices.Equal(a.Ranks, b.Ranks) && slices.Equal(a.Rewrites, b.Rewrites)
}

func encodeVectors(t *testing.T, v vectors) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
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

func buildVectors(t *testing.T) vectors {
	v := vectors{Format: vectorsFormat}
	for _, in := range betweenInputs() {
		got, err := rank.Between(in.Lower, in.Upper)
		in.Want, in.Error = got, errorKind(t, err)
		v.Between = append(v.Between, in)
	}
	for _, in := range spreadInputs() {
		got, err := rank.Spread(in.Lower, in.Upper, in.N)
		if in.Error = errorKind(t, err); err == nil {
			in.Want = got
		}
		v.Spread = append(v.Spread, in)
	}
	for _, in := range placeInputs() {
		got, err := rank.Place(in.Siblings, in.Placement, in.N)
		if in.Error = errorKind(t, err); err == nil {
			in.Want = &got
		}
		v.Place = append(v.Place, in)
	}
	return v
}

func betweenInputs() []betweenCase {
	smallest := "A" + strings.Repeat("0", 26)
	largest := strings.Repeat("z", 27)
	cases := []betweenCase{
		{Name: "empty list", Lower: "", Upper: ""},
		{Name: "append to a0", Lower: "a0"},
		{Name: "append to a1", Lower: "a1"},
		{Name: "append across a digit carry", Lower: "az"},
		{Name: "append to the last negative integer", Lower: "Zz"},
		{Name: "append to a fraction", Lower: "a0V"},
		{Name: "append to the last integer with a head below Z", Lower: "Yzz"},
		{Name: "prepend to a0", Upper: "a0"},
		{Name: "prepend to Zz", Upper: "Zz"},
		{Name: "prepend across a digit borrow", Upper: "Z0"},
		{Name: "prepend to a fraction", Upper: "a0V"},
		{Name: "prepend to the first integer of a longer head", Upper: "b00"},
		{Name: "between consecutive integers", Lower: "a0", Upper: "a1"},
		{Name: "between integers two apart", Lower: "a0", Upper: "a2"},
		{Name: "between a0 and a0V", Lower: "a0", Upper: "a0V"},
		{Name: "between a0V and a1", Lower: "a0V", Upper: "a1"},
		{Name: "across zero", Lower: "Zz", Upper: "a0"},
		{Name: "across integer lengths", Lower: "az", Upper: "b00"},
		{Name: "adjacent digits in a fraction", Lower: "a0V", Upper: "a0W"},
		{Name: "fractions that differ by one digit, upper longer", Lower: "a0V", Upper: "a0W1"},
		{Name: "next to a trailing 1", Lower: "a0", Upper: "a01"},
		{Name: "last digit below the next integer", Lower: "a0z", Upper: "a1"},
		{Name: "long fractions", Lower: "a0" + strings.Repeat("0", 20) + "1", Upper: "a0" + strings.Repeat("0", 20) + "2"},
		{Name: "long shared prefix", Lower: "a0" + strings.Repeat("z", 20), Upper: "a1"},
		{Name: "append to the largest integer", Lower: largest},
		{Name: "append past the largest integer", Lower: largest + "z"},
		{Name: "prepend to the smallest key", Upper: smallest + "1"},
		{Name: "prepend to the second smallest integer", Upper: "A" + strings.Repeat("0", 25) + "1"},
		{Name: "prepend to a long negative integer", Upper: "B" + strings.Repeat("0", 25)},
		{Name: "error: reversed bounds", Lower: "a1", Upper: "a0"},
		{Name: "error: equal bounds", Lower: "a1", Upper: "a1"},
		{Name: "error: trailing zero", Lower: "a00"},
		{Name: "error: bad head", Lower: "!"},
		{Name: "error: integer too short", Lower: "a"},
		{Name: "error: the reserved smallest integer", Lower: smallest},
		{Name: "error: bad integer digit", Lower: "Z!"},
		{Name: "error: bad digit in a long integer", Lower: "b0~"},
		{Name: "error: space", Lower: "Y0 "},
		{Name: "error: bad fraction digit", Lower: "a0-"},
		{Name: "error: invalid upper bound", Upper: "a~"},
		{Name: "error: invalid upper with valid lower", Lower: "a0", Upper: "a1!"},
	}
	return append(cases, randomBetweenInputs()...)
}

// randomBetweenInputs records the steps of random insertions into a list,
// so ports see keys that only come up after many placements.
func randomBetweenInputs() []betweenCase {
	rng := rand.New(rand.NewSource(36))
	var keys, cases = []string{}, []betweenCase{}
	for i := range 80 {
		at := rng.Intn(len(keys) + 1)
		lower, upper := "", ""
		if at > 0 {
			lower = keys[at-1]
		}
		if at < len(keys) {
			upper = keys[at]
		}
		key, _ := rank.Between(lower, upper)
		keys = slices.Insert(keys, at, key)
		cases = append(cases, betweenCase{Name: fmt.Sprintf("random insertion %d", i+1), Lower: lower, Upper: upper})
	}
	return cases
}

func spreadInputs() []spreadCase {
	return []spreadCase{
		{Name: "nothing", Lower: "a0", Upper: "a1", N: 0},
		{Name: "empty list", N: 5},
		{Name: "after a key", Lower: "a5", N: 3},
		{Name: "before a key", Upper: "a0", N: 3},
		{Name: "one between", Lower: "a0", Upper: "a0V", N: 1},
		{Name: "three between", Lower: "a0", Upper: "a1", N: 3},
		{Name: "ten between", Lower: "a0", Upper: "a1", N: 10},
		{Name: "across zero", Lower: "Zz", Upper: "a0", N: 4},
		{Name: "many past the largest integer", Lower: strings.Repeat("z", 27), N: 3},
		{Name: "error: reversed bounds", Lower: "a1", Upper: "a0", N: 2},
		{Name: "error: invalid lower", Lower: "Z!", N: 2},
		{Name: "error: invalid upper", Upper: "a~", N: 2},
	}
}

func placeInputs() []placeCase {
	top, bottom := rank.Placement{Position: rank.Top}, rank.Placement{Position: rank.Bottom}
	before := func(id int64) rank.Placement { return rank.Placement{Position: rank.Before, AnchorID: id} }
	after := func(id int64) rank.Placement { return rank.Placement{Position: rank.After, AnchorID: id} }
	cases := []placeCase{
		{Name: "top of an empty list", Siblings: siblings(), Placement: top, N: 1},
		{Name: "bottom of an empty list", Siblings: siblings(), Placement: bottom, N: 1},
		{Name: "three at the top of an empty list", Siblings: siblings(), Placement: top, N: 3},
		{Name: "top", Siblings: siblings("a0", "a1"), Placement: top, N: 1},
		{Name: "three at the top", Siblings: siblings("a0", "a1"), Placement: top, N: 3},
		{Name: "bottom", Siblings: siblings("a0", "a1"), Placement: bottom, N: 1},
		{Name: "three at the bottom", Siblings: siblings("a0", "a1"), Placement: bottom, N: 3},
		{Name: "before the first", Siblings: siblings("a0", "a1", "a2"), Placement: before(1), N: 1},
		{Name: "after the first", Siblings: siblings("a0", "a1", "a2"), Placement: after(1), N: 1},
		{Name: "before the middle", Siblings: siblings("a0", "a1", "a2"), Placement: before(2), N: 1},
		{Name: "after the middle, three", Siblings: siblings("a0", "a1", "a2"), Placement: after(2), N: 3},
		{Name: "before the last", Siblings: siblings("a0", "a1", "a2"), Placement: before(3), N: 1},
		{Name: "after the last", Siblings: siblings("a0", "a1", "a2"), Placement: after(3), N: 2},
		{Name: "only item, before", Siblings: siblings("a0"), Placement: before(1), N: 1},
		{Name: "only item, after", Siblings: siblings("a0"), Placement: after(1), N: 1},
		{Name: "top above a tie", Siblings: siblings("a0", "a0"), Placement: top, N: 1},
		{Name: "bottom below a tie", Siblings: siblings("a0", "a0"), Placement: bottom, N: 1},
		{Name: "beside a tie, not across it", Siblings: siblings("a0", "a0", "a1"), Placement: after(2), N: 1},
		{Name: "tie: whole list, after the first", Siblings: siblings("a0", "a0", "a0"), Placement: after(1), N: 1},
		{Name: "tie: whole list, before the last, two", Siblings: siblings("a0", "a0", "a0"), Placement: before(3), N: 2},
		{Name: "tie: run between neighbours", Siblings: siblings("a0", "a01", "a01", "a01", "a1"), Placement: after(2), N: 1},
		{Name: "tie: run at the top", Siblings: siblings("a0", "a0", "a1"), Placement: before(2), N: 1},
		{Name: "tie: run at the bottom", Siblings: siblings("Zx", "a0", "a0"), Placement: after(2), N: 4},
		{Name: "tie: a respaced rank equals the old one", Siblings: siblings("Zz", "a0", "a0"), Placement: after(2), N: 1},
		{Name: "tie: two runs, only one respaced", Siblings: siblings("a0", "a0", "a1", "a1"), Placement: after(3), N: 1},
		{Name: "tie: long run", Siblings: siblings("a0", "a1", "a1", "a1", "a1", "a1", "a1", "a1", "a2"), Placement: before(5), N: 2},
		{Name: "corrupt rank away from the place", Siblings: siblings("Z!", "a0", "a1"), Placement: bottom, N: 1},
		{Name: "tie of corrupt ranks across the place", Siblings: siblings("a0", "a~", "a~"), Placement: after(2), N: 1},
		{Name: "empty rank beside the place", Siblings: siblings("", "a0"), Placement: after(1), N: 1},
		{Name: "tie of empty ranks across the place", Siblings: siblings("", "", "a0"), Placement: after(1), N: 1},
		{Name: "error: no items", Siblings: siblings("a0"), Placement: top, N: 0},
		{Name: "error: unknown position", Siblings: siblings("a0"), Placement: rank.Placement{Position: "middle"}, N: 1},
		{Name: "error: anchor on top", Siblings: siblings("a0"), Placement: rank.Placement{Position: rank.Top, AnchorID: 1}, N: 1},
		{Name: "error: anchor on bottom", Siblings: siblings("a0"), Placement: rank.Placement{Position: rank.Bottom, AnchorID: 1}, N: 1},
		{Name: "error: anchor not in the list", Siblings: siblings("a0", "a1"), Placement: after(9), N: 1},
		{Name: "error: no anchor", Siblings: siblings("a0"), Placement: rank.Placement{Position: rank.Before}, N: 1},
		{Name: "error: anchor in an empty list", Siblings: siblings(), Placement: before(1), N: 1},
		{Name: "error: unsorted ranks", Siblings: siblings("a1", "a0"), Placement: bottom, N: 1},
		{Name: "error: unsorted ids in a tie", Siblings: []rank.Ranked{{ID: 2, Rank: "a0"}, {ID: 1, Rank: "a0"}}, Placement: bottom, N: 1},
		{Name: "error: corrupt rank beside the place", Siblings: siblings("a0", "a1", "a~"), Placement: bottom, N: 1},
		{Name: "error: corrupt rank around a tie", Siblings: siblings("Z!", "a0", "a0"), Placement: after(2), N: 1},
	}
	return append(cases, randomPlaceInputs()...)
}

// randomPlaceInputs places items into random lists. It has its own
// generator, so a change to the property tests leaves the recorded cases
// alone.
func randomPlaceInputs() []placeCase {
	rng := rand.New(rand.NewSource(36))
	positions := []rank.Position{rank.Top, rank.Bottom, rank.Before, rank.After}
	var cases []placeCase
	for len(cases) < 60 {
		list := randomSiblings(rng)
		at := rank.Placement{Position: positions[rng.Intn(len(positions))]}
		if at.Position == rank.Before || at.Position == rank.After {
			if len(list) == 0 {
				continue
			}
			at.AnchorID = list[rng.Intn(len(list))].ID
		}
		cases = append(cases, placeCase{Name: fmt.Sprintf("random %d", len(cases)+1), Siblings: list, Placement: at, N: 1 + rng.Intn(3)})
	}
	return cases
}

// randomSiblings builds a sorted list of up to six items whose ranks repeat
// often.
func randomSiblings(rng *rand.Rand) []rank.Ranked {
	pool := []string{"Zx", "Zz", "a0", "a0V", "a1", "a2"}
	ranks := make([]string, rng.Intn(7))
	for i := range ranks {
		ranks[i] = pool[rng.Intn(len(pool))]
	}
	slices.Sort(ranks)
	return siblings(ranks...)
}

// siblings numbers the items of a list from 1. It never returns nil, so an
// empty list is [] in the file.
func siblings(ranks ...string) []rank.Ranked {
	out := make([]rank.Ranked, len(ranks))
	for i, r := range ranks {
		out[i] = rank.Ranked{ID: int64(i + 1), Rank: r}
	}
	return out
}
