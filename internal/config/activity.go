package config

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type fileActivity struct {
	Show       *bool  `toml:"show"`
	LiveWithin string `toml:"live_within"`
	Blink      *bool  `toml:"blink"`
}

type activityLayer struct {
	show       *bool
	liveWithin *time.Duration
	blink      *bool
}

func parseActivity(raw fileActivity) (activityLayer, error) {
	layer := activityLayer{show: raw.Show, blink: raw.Blink}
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
	if top.blink != nil {
		merged.blink = top.blink
	}
	return merged
}

func (l activityLayer) resolve() Activity {
	activity := Activity{Show: true, LiveWithin: DefaultLiveWithin, Blink: true}
	if l.show != nil {
		activity.Show = *l.show
	}
	if l.liveWithin != nil {
		activity.LiveWithin = *l.liveWithin
	}
	if l.blink != nil {
		activity.Blink = *l.blink
	}
	return activity
}
