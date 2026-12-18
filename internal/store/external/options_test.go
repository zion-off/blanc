package external_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
)

func TestConfigFromOptions(t *testing.T) {
	cases := []struct {
		name string
		opts store.Options
		want external.Config
	}{
		{"defaults leave the knobs unset", store.Options{"dsn": "x"}, external.Config{Options: store.Options{"dsn": "x"}}},
		{"values are parsed and not forwarded", store.Options{"command": "c", "max_restarts": "3", "request_timeout": "45s", "dsn": "x"},
			external.Config{Options: store.Options{"dsn": "x"}, MaxRestarts: 3, RequestTimeout: 45 * time.Second}},
		{"zero disables", store.Options{"max_restarts": "0", "request_timeout": "0"},
			external.Config{Options: store.Options{}, MaxRestarts: external.NoRestarts, RequestTimeout: external.NoTimeout}},
		{"zero duration with unit disables", store.Options{"request_timeout": "0s"},
			external.Config{Options: store.Options{}, RequestTimeout: external.NoTimeout}},
	}
	for _, tc := range cases {
		got, err := external.ConfigFromOptions(tc.opts)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestConfigFromOptions_RejectsBadValues(t *testing.T) {
	bad := []store.Options{
		{"max_restarts": "many"},
		{"max_restarts": "-1"},
		{"request_timeout": "soon"},
		{"request_timeout": "-5s"},
		{"request_timeout": "30"},
	}
	for _, opts := range bad {
		if _, err := external.ConfigFromOptions(opts); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%v: got %v, want ErrInvalid", opts, err)
		}
	}
}
