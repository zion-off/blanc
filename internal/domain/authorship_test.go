package domain_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func author(t *testing.T, raw string) domain.Author {
	t.Helper()
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestParseAuthor(t *testing.T) {
	got, err := domain.ParseAuthor("  claude:abc ")
	if err != nil || got.String() != "claude:abc" || got.IsZero() {
		t.Fatalf("ParseAuthor = %q, %v", got, err)
	}
	if user := author(t, "user"); user != domain.UserAuthor {
		t.Errorf("ParseAuthor(user) = %v, want UserAuthor", user)
	}
	if !(domain.Author{}).IsZero() || domain.UserAuthor.IsZero() {
		t.Error("only the zero Author is unset")
	}
	for _, bad := range []string{"", "  ", "a\nb", "a\tb", "x\x00y", strings.Repeat("x", domain.MaxAuthorLen+1)} {
		if _, err := domain.ParseAuthor(bad); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ParseAuthor(%q): got %v, want ErrInvalid", bad, err)
		}
	}
}

func TestAuthor_JSONRoundTripsAndValidatesWhatItDecodes(t *testing.T) {
	raw, err := json.Marshal(struct {
		By domain.Author `json:"by"`
	}{author(t, "claude:abc")})
	if err != nil || string(raw) != `{"by":"claude:abc"}` {
		t.Fatalf("Marshal = %s, %v", raw, err)
	}
	var back struct {
		By domain.Author `json:"by"`
	}
	if err := json.Unmarshal(raw, &back); err != nil || back.By.String() != "claude:abc" {
		t.Fatalf("Unmarshal = %+v, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"by":""}`), &back); err != nil || !back.By.IsZero() {
		t.Errorf("an empty author must decode as unset: %+v, %v", back, err)
	}
	for _, bad := range []string{`{"by":"a\nb"}`, `{"by":"a\tb"}`, `{"by":"` + strings.Repeat("x", domain.MaxAuthorLen+1) + `"}`} {
		if err := json.Unmarshal([]byte(bad), &back); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Unmarshal(%s): got %v, want ErrInvalid", bad, err)
		}
	}
}

func TestMetaWith(t *testing.T) {
	base := domain.Meta{"a": "1", "b": "2"}
	next, err := base.With(domain.MetaPatch{Set: map[string]string{"b": "3", "claude.session": "x"}, Unset: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 2 || next["b"] != "3" || next["claude.session"] != "x" {
		t.Fatalf("With = %v", next)
	}
	if len(base) != 2 || base["a"] != "1" || base["b"] != "2" {
		t.Fatalf("With changed its receiver: %v", base)
	}
}

func TestMetaWith_EmptyPatchReturnsTheReceiverUnchanged(t *testing.T) {
	for name, base := range map[string]domain.Meta{"nil": nil, "empty": {}, "keys": {"a": "1"}} {
		next, err := base.With(domain.MetaPatch{})
		if err != nil || !reflect.DeepEqual(next, base) || (next == nil) != (base == nil) {
			t.Errorf("%s: With = %#v, %v; want %#v", name, next, err, base)
		}
	}
}

func TestMetaWith_RejectsAKeyThatIsBothSetAndRemoved(t *testing.T) {
	base := domain.Meta{"a": "1"}
	patch := domain.MetaPatch{Set: domain.Meta{"a": "2"}, Unset: []string{"a"}}
	if _, err := base.With(patch); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}

func TestMeta_KeysAreSortedAndJSONIsNeverNull(t *testing.T) {
	if got := (domain.Meta{"b": "1", "a": "2", "c": "3"}).Keys(); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("Keys = %v", got)
	}
	if got := domain.Meta(nil).Keys(); len(got) != 0 {
		t.Errorf("Keys of nil = %v", got)
	}
	for name, m := range map[string]domain.Meta{"nil": nil, "empty": {}} {
		raw, err := json.Marshal(struct {
			Meta domain.Meta `json:"meta"`
		}{m})
		if err != nil || string(raw) != `{"meta":{}}` {
			t.Errorf("%s: Marshal = %s, %v", name, raw, err)
		}
	}
}

func TestMetaWith_Limits(t *testing.T) {
	tooMany := map[string]string{}
	for i := range domain.MaxMetaKeys + 1 {
		tooMany[fmt.Sprintf("k%d", i)] = "v"
	}
	cases := map[string]domain.MetaPatch{
		"empty key":        {Set: map[string]string{"": "v"}},
		"upper case key":   {Set: map[string]string{"Key": "v"}},
		"leading dot":      {Set: map[string]string{".key": "v"}},
		"space in key":     {Set: map[string]string{"a b": "v"}},
		"long key":         {Set: map[string]string{strings.Repeat("k", domain.MaxMetaKeyLen+1): "v"}},
		"long value":       {Set: map[string]string{"k": strings.Repeat("v", domain.MaxMetaValueLen+1)}},
		"newline in value": {Set: map[string]string{"k": "a\nb"}},
		"control in value": {Set: map[string]string{"k": "a\x07b"}},
		"bad unset key":    {Unset: []string{"Bad Key"}},
		"too many keys":    {Set: tooMany},
	}
	for name, patch := range cases {
		if _, err := (domain.Meta{}).With(patch); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
	ok := domain.MetaPatch{Set: map[string]string{
		strings.Repeat("k", domain.MaxMetaKeyLen): strings.Repeat("é", domain.MaxMetaValueLen),
		"a.b_c-d": "",
		"9":       "digits first",
	}}
	if _, err := (domain.Meta{}).With(ok); err != nil {
		t.Errorf("boundary values rejected: %v", err)
	}
}
