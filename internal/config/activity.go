package config

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type fileActivity struct {
	Show       *bool  `toml:"show"`
	LiveWithin string `toml:"live_within"`
	Fade       *bool  `toml:"fade"`
}

type activityLayer struct {
	show       *bool
	liveWithin *time.Duration
	fade       *bool
}

func parseActivity(raw fileActivity) (activityLayer, error) {
	layer := activityLayer{show: raw.Show, fade: raw.Fade}
	if raw.LiveWithin == "" {
		return layer, nil
	}
	d, err := time.ParseDuration(raw.LiveWithin)
	if err != nil || d < 0 {
		return activityLayer{}, domain.Invalid("activity.live_within %q must be a duration such as 10m, or 0s to highlight nothing", raw.LiveWithin)
	}
	layer.liveWithin = &d
	return layer, nil
}

func (base activityLayer) overlay(top activityLayer) activityLayer {
	merged := base
	if top.show != nil {
		merged.show = top.show
	}
	if top.liveWithin != nil {
		merged.liveWithin = top.liveWithin
	}
	if top.fade != nil {
		merged.fade = top.fade
	}
	return merged
}

func (l activityLayer) resolve() Activity {
	activity := Activity{Show: true, LiveWithin: DefaultLiveWithin, Fade: true}
	if l.show != nil {
		activity.Show = *l.show
	}
	if l.liveWithin != nil {
		activity.LiveWithin = *l.liveWithin
	}
	if l.fade != nil {
		activity.Fade = *l.fade
	}
	return activity
}
