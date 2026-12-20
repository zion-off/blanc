package domain_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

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

func TestNewItem_RecordsCreatorAndInitialMetadata(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	claude := author(t, "claude:abc")
	it, err := domain.NewItem(1, domain.ItemDraft{Title: "t", Meta: domain.Meta{"pr": "12"}}, "a0", claude, at)
	if err != nil {
		t.Fatal(err)
	}
	if it.CreatedBy != claude || it.UpdatedBy != claude || it.Meta["pr"] != "12" {
		t.Errorf("NewItem = %+v", it)
	}
	if _, err := domain.NewItem(1, domain.ItemDraft{Title: "t", Meta: domain.Meta{"Bad Key": "x"}}, "a0", domain.UserAuthor, at); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("NewItem with a bad metadata key: got %v, want ErrInvalid", err)
	}
}

func TestItemApply_RecordsTheLastAuthorAndMergesMetadataPerKey(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mark := author(t, "mark:7")
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "t", Meta: domain.Meta{"a": "1", "b": "2"}}, "a0", domain.UserAuthor, at)
	title := "renamed"
	patch := domain.ItemPatch{Title: &title, Meta: domain.MetaPatch{Set: domain.Meta{"b": "3"}, Unset: []string{"a"}}}
	if err := it.Apply(patch, mark, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if it.CreatedBy != domain.UserAuthor || it.UpdatedBy != mark || len(it.Meta) != 1 || it.Meta["b"] != "3" {
		t.Errorf("Apply = %+v", it)
	}
}

func TestItemApply_ReplacesTheCreatorAndRecordsWhoDidIt(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mark, claude := author(t, "mark:7"), author(t, "claude:abc")
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "t"}, "a0", domain.UserAuthor, at)
	if err := it.Apply(domain.ItemPatch{Creator: &claude}, mark, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if it.CreatedBy != claude || it.UpdatedBy != mark || !it.CreatedAt.Equal(at) || !it.UpdatedAt.After(at) {
		t.Errorf("Apply = %+v, want created_by claude:abc, updated_by mark:7 and created_at kept", it)
	}
}

func TestItemApply_RejectsAnEmptyCreatorAndChangesNothing(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "t"}, "a0", domain.UserAuthor, at)
	title, empty := "renamed", domain.Author{}
	if err := it.Apply(domain.ItemPatch{Title: &title, Creator: &empty}, author(t, "mark:7"), at.Add(time.Hour)); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("Apply: got %v, want ErrInvalid", err)
	}
	if it.Title != "t" || it.CreatedBy != domain.UserAuthor || it.UpdatedBy != domain.UserAuthor {
		t.Errorf("a rejected patch must leave the item alone: %+v", it)
	}
}

func TestItemApply_RejectedMetadataChangesNothing(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "t"}, "a0", domain.UserAuthor, at)
	title := "renamed"
	bad := domain.ItemPatch{Title: &title, Meta: domain.MetaPatch{Set: domain.Meta{"Bad Key": "x"}}}
	if err := it.Apply(bad, author(t, "mark:7"), at.Add(time.Hour)); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("Apply: got %v, want ErrInvalid", err)
	}
	if it.Title != "t" || it.UpdatedBy != domain.UserAuthor || !it.UpdatedAt.Equal(at) {
		t.Errorf("a rejected patch must leave the item alone: %+v", it)
	}
}

func TestItemApply_WithoutMetadataKeepsTheMetadata(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "t"}, "a0", domain.UserAuthor, at)
	status := domain.StatusDone
	if err := it.Apply(domain.ItemPatch{Status: &status}, domain.UserAuthor, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if it.Meta != nil {
		t.Errorf("Meta = %#v, want it left nil", it.Meta)
	}
}

func TestItemPlace_RecordsTheAuthorButRerankKeepsTheLastOne(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mark, claude := author(t, "mark:7"), author(t, "claude:abc")
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "t"}, "a0", domain.UserAuthor, at)
	title := "renamed"
	if err := it.Apply(domain.ItemPatch{Title: &title}, mark, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	it.Rerank("a1", at.Add(2*time.Minute))
	if it.Rank != "a1" || it.UpdatedBy != mark || !it.UpdatedAt.After(at.Add(time.Minute)) {
		t.Errorf("Rerank = %+v", it)
	}
	it.Place(2, "b0", claude, at.Add(time.Hour))
	if it.ListID != 2 || it.Rank != "b0" || it.UpdatedBy != claude || it.CreatedBy != domain.UserAuthor {
		t.Errorf("Place = %+v", it)
	}
}

func TestListApply_RecordsAuthorshipAndMetadata(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mark, claude := author(t, "mark:7"), author(t, "claude:abc")
	l, err := domain.NewList("Work", "", domain.UserAuthor, at)
	if err != nil || l.CreatedBy != domain.UserAuthor || l.UpdatedBy != domain.UserAuthor {
		t.Fatalf("NewList = %+v, %v", l, err)
	}
	if err := l.Apply(domain.ListPatch{Meta: domain.MetaPatch{Set: domain.Meta{"mark.run": "7"}}}, mark, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if l.UpdatedBy != mark || l.Meta["mark.run"] != "7" || l.CreatedBy != domain.UserAuthor {
		t.Errorf("Apply = %+v", l)
	}
	l.SetArchived(true, claude, at.Add(2*time.Hour))
	if !l.Archived || l.UpdatedBy != claude {
		t.Errorf("SetArchived = %+v", l)
	}
}

func TestPatchEmpty(t *testing.T) {
	title := "t"
	if !(domain.ItemPatch{}).Empty() || (domain.ItemPatch{Title: &title}).Empty() || (domain.ItemPatch{Meta: domain.MetaPatch{Unset: []string{"k"}}}).Empty() || (domain.ItemPatch{Creator: &domain.UserAuthor}).Empty() {
		t.Error("ItemPatch.Empty is wrong")
	}
	if !(domain.ListPatch{}).Empty() || (domain.ListPatch{Name: &title}).Empty() || (domain.ListPatch{Meta: domain.MetaPatch{Set: map[string]string{"k": "v"}}}).Empty() {
		t.Error("ListPatch.Empty is wrong")
	}
}
