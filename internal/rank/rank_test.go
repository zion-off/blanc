package rank_test

import (
	"errors"
	"math/rand"
	"sort"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/rank"
)

func TestBetween_Known(t *testing.T) {
	cases := []struct{ lower, upper, want string }{
		{"", "", "a0"},
		{"a0", "", "a1"},
		{"a1", "", "a2"},
		{"", "a0", "Zz"},
		{"", "Zz", "Zy"},
		{"a0", "a1", "a0V"},
		{"a0V", "a1", "a0l"},
		{"Zz", "a0", "ZzV"},
		{strings.Repeat("z", 27), "", strings.Repeat("z", 27) + "V"},
		{"a0", "a0V", "a0G"},
		{"a1", "a2", "a1V"},
	}
	for _, tc := range cases {
		got, err := rank.Between(tc.lower, tc.upper)
		if err != nil {
			t.Fatalf("Between(%q, %q): %v", tc.lower, tc.upper, err)
		}
		if got != tc.want {
			t.Errorf("Between(%q, %q) = %q, want %q", tc.lower, tc.upper, got, tc.want)
		}
	}
}

func TestBetween_Errors(t *testing.T) {
	if _, err := rank.Between("a1", "a0"); !errors.Is(err, rank.ErrOrder) {
		t.Errorf("reversed bounds: got %v, want ErrOrder", err)
	}
	if _, err := rank.Between("a1", "a1"); !errors.Is(err, rank.ErrOrder) {
		t.Errorf("equal bounds: got %v, want ErrOrder", err)
	}
	for _, bad := range []string{"a00", "!", "a", "A00000000000000000000000000"} {
		if _, err := rank.Between(bad, ""); !errors.Is(err, rank.ErrInvalidKey) {
			t.Errorf("Between(%q, \"\"): got %v, want ErrInvalidKey", bad, err)
		}
	}
}

func TestBetween_RejectsBadIntegerDigits(t *testing.T) {
	for _, bad := range []string{"Z!", "a~", "b0~", "Y0 ", "a\x00"} {
		calls := map[string]func() (string, error){
			"lower": func() (string, error) { return rank.Between(bad, "") },
			"upper": func() (string, error) { return rank.Between("", bad) },
			"both":  func() (string, error) { return rank.Between(bad, bad) },
		}
		for position, call := range calls {
			if got, err := call(); !errors.Is(err, rank.ErrInvalidKey) {
				t.Errorf("%q as %s bound: got %q, %v; want ErrInvalidKey", bad, position, got, err)
			}
		}
	}
}

func TestBetween_BelowTheSecondSmallestIntegerStaysValid(t *testing.T) {
	smallest := "A" + strings.Repeat("0", 26)
	upper := "A" + strings.Repeat("0", 25) + "1"
	key, err := rank.Between("", upper)
	if err != nil {
		t.Fatal(err)
	}
	if key == smallest || key >= upper {
		t.Fatalf("Between(\"\", %q) = %q, want a valid key below it", upper, key)
	}
	if _, err := rank.Between("", key); err != nil {
		t.Errorf("Between(\"\", %q): %v", key, err)
	}
}

func TestBetween_PrependsAndAppendsPastTheIntegerRangeKeepWorking(t *testing.T) {
	low, high := "A"+strings.Repeat("0", 26)+"1", strings.Repeat("z", 27)
	for range 100 {
		next, err := rank.Between("", low)
		if err != nil || next >= low {
			t.Fatalf("Between(\"\", %q) = %q, %v", low, next, err)
		}
		low = next
		if next, err = rank.Between(high, ""); err != nil || next <= high {
			t.Fatalf("Between(%q, \"\") = %q, %v", high, next, err)
		}
		high = next
	}
}

func TestBetween_AppendKeepsKeysShort(t *testing.T) {
	last := ""
	for i := range 10000 {
		next, err := rank.Between(last, "")
		if err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
		if next <= last {
			t.Fatalf("append %d: %q not after %q", i, next, last)
		}
		last = next
	}
	if len(last) > 6 {
		t.Errorf("key after 10000 appends is %d chars (%q), want at most 6", len(last), last)
	}
}

func TestBetween_PrependKeepsKeysShort(t *testing.T) {
	first := ""
	for i := range 10000 {
		next, err := rank.Between("", first)
		if err != nil {
			t.Fatalf("prepend %d: %v", i, err)
		}
		if first != "" && next >= first {
			t.Fatalf("prepend %d: %q not before %q", i, next, first)
		}
		first = next
	}
	if len(first) > 6 {
		t.Errorf("key after 10000 prepends is %d chars (%q), want at most 6", len(first), first)
	}
}

func TestBetween_RandomInsertionsStaySorted(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	keys := []string{}
	for i := range 2000 {
		at := rng.Intn(len(keys) + 1)
		lower, upper := "", ""
		if at > 0 {
			lower = keys[at-1]
		}
		if at < len(keys) {
			upper = keys[at]
		}
		key, err := rank.Between(lower, upper)
		if err != nil {
			t.Fatalf("insert %d at %d between %q and %q: %v", i, at, lower, upper, err)
		}
		if (lower != "" && key <= lower) || (upper != "" && key >= upper) {
			t.Fatalf("insert %d: %q not strictly between %q and %q", i, key, lower, upper)
		}
		keys = append(keys, "")
		copy(keys[at+1:], keys[at:])
		keys[at] = key
	}
	if !sort.StringsAreSorted(keys) {
		t.Fatal("keys are not sorted after random insertions")
	}
}

func TestBetween_RepeatedInsertAtSamePositionGrowsSlowly(t *testing.T) {
	lower, upper := "a0", "a1"
	for i := range 200 {
		key, err := rank.Between(lower, upper)
		if err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		upper = key
	}
	if len(upper) > 150 {
		t.Errorf("key length %d after 200 same-slot inserts is unreasonably long", len(upper))
	}
}

func TestSpread(t *testing.T) {
	smallest := "A" + strings.Repeat("0", 26)
	largest := strings.Repeat("z", 27)
	cases := []struct {
		lower, upper string
		n, maxLen    int
	}{
		{"a0", "a1", 10000, 5},
		{"a0", "a1", 3, 3},
		{"a0", "a0V", 1, 3},
		{"", "", 100, 3},
		{"", smallest + "1", 50, 0},
		{largest, "", 50, 0},
		{smallest + "1", smallest + "2", 1000, 0},
		{"a01", "", 7, 0},
	}
	for _, tc := range cases {
		keys, err := rank.Spread(tc.lower, tc.upper, tc.n)
		if err != nil {
			t.Fatalf("Spread(%q, %q, %d): %v", tc.lower, tc.upper, tc.n, err)
		}
		if len(keys) != tc.n {
			t.Fatalf("Spread(%q, %q, %d) gave %d keys", tc.lower, tc.upper, tc.n, len(keys))
		}
		prev := tc.lower
		for i, key := range keys {
			if (prev != "" && key <= prev) || (tc.upper != "" && key >= tc.upper) {
				t.Fatalf("Spread(%q, %q, %d)[%d] = %q, not strictly between %q and %q", tc.lower, tc.upper, tc.n, i, key, prev, tc.upper)
			}
			if _, err := rank.Between(key, ""); err != nil {
				t.Fatalf("Spread(%q, %q, %d)[%d] = %q is not a valid key: %v", tc.lower, tc.upper, tc.n, i, key, err)
			}
			if tc.maxLen > 0 && len(key) > tc.maxLen {
				t.Errorf("Spread(%q, %q, %d)[%d] = %q is longer than %d", tc.lower, tc.upper, tc.n, i, key, tc.maxLen)
			}
			prev = key
		}
	}
	if keys, err := rank.Spread("a0", "a1", 0); err != nil || len(keys) != 0 {
		t.Errorf("Spread of nothing = %v, %v", keys, err)
	}
	if _, err := rank.Spread("a1", "a0", 2); !errors.Is(err, rank.ErrOrder) {
		t.Errorf("reversed bounds: got %v, want ErrOrder", err)
	}
	if _, err := rank.Spread("Z!", "", 2); !errors.Is(err, rank.ErrInvalidKey) {
		t.Errorf("corrupt bound: got %v, want ErrInvalidKey", err)
	}
}

func TestSpread_OpenEndStepsLikeRepeatedAppends(t *testing.T) {
	cases := []struct {
		lower, upper string
		want         []string
	}{
		{"", "", []string{"a0", "a1", "a2"}},
		{"a5", "", []string{"a6", "a7", "a8"}},
		{"", "a0", []string{"Zx", "Zy", "Zz"}},
		{"a0", "a1", []string{"a0G", "a0V", "a0l"}},
	}
	for _, tc := range cases {
		got, err := rank.Spread(tc.lower, tc.upper, len(tc.want))
		if err != nil {
			t.Fatalf("Spread(%q, %q, %d): %v", tc.lower, tc.upper, len(tc.want), err)
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("Spread(%q, %q, %d) = %v, want %v", tc.lower, tc.upper, len(tc.want), got, tc.want)
		}
	}
}
