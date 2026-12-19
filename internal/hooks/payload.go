package hooks

import (
	"encoding/json"
	"strconv"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/payload"
)

func encode(e domain.Event) ([]byte, error) {
	return json.Marshal(payload.FromEvent(e))
}

func environment(e domain.Event) []string {
	env := []string{"BLANC_EVENT=" + e.Name, "BLANC_EVENT_AUTHOR=" + e.Author.String(), EnvInHook + "=1"}
	if l := e.List; l != nil {
		env = append(env, "BLANC_LIST_ID="+strconv.FormatInt(l.ID, 10), "BLANC_LIST_NAME="+l.Name)
	}
	if it := e.Item; it != nil {
		env = append(env,
			"BLANC_LIST_ID="+strconv.FormatInt(it.ListID, 10),
			"BLANC_ITEM_ID="+strconv.FormatInt(it.ID, 10),
			"BLANC_ITEM_TITLE="+it.Title,
			"BLANC_ITEM_STATUS="+it.Status,
			"BLANC_ITEM_PREVIOUS_STATUS="+e.PreviousStatus,
		)
	}
	if s := e.Status; s != nil {
		env = append(env, "BLANC_STATUS_KEY="+s.Key)
	}
	return env
}
