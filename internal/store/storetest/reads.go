package storetest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func testByLists(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	work := newList(t, st, "Work")
	empty := newList(t, st, "Empty")
	home := newList(t, st, "Home")
	archived := newList(t, st, "Archived")
	archived.SetArchived(true, domain.UserAuthor, epoch.Add(time.Hour))
	if _, err := st.Lists().Update(ctx, archived, epoch); err != nil {
		t.Fatal(err)
	}
	w := createItems(t, st, work.ID, domain.PlaceBottom(), draftItems(t, work.ID, "w1", "w2", "w3")...)
	top := placeItem(t, st, work.ID, domain.PlaceTop(), "w0", domain.StatusDone)
	h := createItems(t, st, home.ID, domain.PlaceBottom(), draftItems(t, home.ID, "h1")...)
	a := createItems(t, st, archived.ID, domain.PlaceBottom(), draftItems(t, archived.ID, "a1")...)

	got := byLists(t, st, domain.ListsOf(home.ID, unknownID, work.ID, home.ID, empty.ID, archived.ID), domain.ItemFilter{})
	want := []listWant{
		{home.ID, idsOf(h)},
		{unknownID, nil},
		{work.ID, append([]int64{top.ID}, idsOf(w)...)},
		{empty.ID, nil},
		{archived.ID, idsOf(a)},
	}
	checkLists(t, "list_ids: one entry per distinct id in the order given, unknown and empty lists with no items, archived lists included", got, want)

	got = byLists(t, st, domain.ListScope{ListIDs: []int64{archived.ID, work.ID}, IncludeArchived: true}, domain.ItemFilter{})
	checkLists(t, "include_archived has no effect with list_ids", got, []listWant{{archived.ID, idsOf(a)}, {work.ID, append([]int64{top.ID}, idsOf(w)...)}})

	got = byLists(t, st, domain.ListScope{AllLists: true}, domain.ItemFilter{})
	want = []listWant{{work.ID, append([]int64{top.ID}, idsOf(w)...)}, {empty.ID, nil}, {home.ID, idsOf(h)}}
	checkLists(t, "all_lists: every list that is not archived, by id, empty ones included", got, want)

	got = byLists(t, st, domain.ListScope{AllLists: true, IncludeArchived: true}, domain.ItemFilter{})
	want = append(want, listWant{archived.ID, idsOf(a)})
	checkLists(t, "all_lists with include_archived", got, want)

	got = byLists(t, st, domain.ListsOf(work.ID, home.ID), domain.ItemFilter{Statuses: []string{domain.StatusDone}})
	checkLists(t, "a filter keeps an entry whose items all fail it", got, []listWant{{work.ID, []int64{top.ID}}, {home.ID, nil}})

	got = byLists(t, st, domain.ListScope{AllLists: true}, domain.ItemFilter{Text: "W2"})
	checkLists(t, "a text filter over all lists", got, []listWant{{work.ID, []int64{w[1].ID}}, {empty.ID, nil}, {home.ID, nil}})

	for name, scope := range map[string]domain.ListScope{
		"both list_ids and all_lists": {ListIDs: []int64{work.ID}, AllLists: true},
		"neither":                     {},
		"empty list_ids":              domain.ListsOf(),
	} {
		if _, err := st.Items().ByLists(ctx, scope, domain.ItemFilter{}); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("scope with %s: got %v, want ErrInvalid", name, err)
		}
	}
}

type listWant struct {
	listID int64
	items  []int64
}

func byLists(t *testing.T, st app.Store, scope domain.ListScope, filter domain.ItemFilter) []domain.ListItems {
	t.Helper()
	lists, err := st.Items().ByLists(context.Background(), scope, filter)
	if err != nil {
		t.Fatalf("ByLists(%+v, %+v): %v", scope, filter, err)
	}
	return lists
}

func checkLists(t *testing.T, what string, got []domain.ListItems, want []listWant) {
	t.Helper()
	ok := len(got) == len(want)
	for i := 0; ok && i < len(want); i++ {
		ok = got[i].ListID == want[i].listID && slices.Equal(idsOf(got[i].Items), want[i].items) && got[i].Items != nil
	}
	if !ok {
		t.Errorf("%s: got %v, want %v", what, describeLists(got), want)
	}
}

func describeLists(lists []domain.ListItems) []listWant {
	out := make([]listWant, len(lists))
	for i, l := range lists {
		out[i] = listWant{l.ListID, idsOf(l.Items)}
	}
	return out
}

func testItemsGet(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	work := newList(t, st, "Work")
	home := newList(t, st, "Home")
	w := createItems(t, st, work.ID, domain.PlaceBottom(), draftItems(t, work.ID, "w1", "w2")...)
	h := createItems(t, st, home.ID, domain.PlaceBottom(), draftItems(t, home.ID, "h1")...)

	got, err := st.Items().Get(ctx, []int64{w[1].ID, unknownID, h[0].ID, w[1].ID, w[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{w[1].ID, h[0].ID, w[0].ID}; !slices.Equal(idsOf(got), want) {
		t.Errorf("Get = %v, want %v: the items that exist, each once, in the order first asked for", idsOf(got), want)
	}
	for _, it := range got {
		if it.ID == h[0].ID && it.ListID != home.ID {
			t.Errorf("Get returned %+v, want it in list %d", it, home.ID)
		}
	}
	if none, err := st.Items().Get(ctx, []int64{unknownID}); err != nil || len(none) != 0 {
		t.Errorf("Get of an unknown id = %+v, %v; want no items and no error", none, err)
	}
	if _, err := st.Items().Get(ctx, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("Get with no ids: got %v, want ErrInvalid", err)
	}
}
