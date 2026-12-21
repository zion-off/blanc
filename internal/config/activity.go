package config

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type fileActivity struct {
	Show              *bool  `toml:"show"`
	LiveWithin        string `toml:"live_within"`
	Fade              *bool  `toml:"fade"`
	AutoHideAfterDays *int   `toml:"auto_hide_after_days"`
}

type activityLayer struct {
	show          *bool
	liveWithin    *time.Duration
	fade          *bool
	autoHideAfter *int
}

func parseActivity(raw fileActivity) (activityLayer, error) {
	layer := activityLayer{show: raw.Show, fade: raw.Fade, autoHideAfter: raw.AutoHideAfterDays}
	if days := raw.AutoHideAfterDays; days != nil && *days < 0 {
		return activityLayer{}, domain.Invalid("activity.auto_hide_after_days %d must be a number of days, or 0 to hide nothing", *days)
	}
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
	if top.autoHideAfter != nil {
		merged.autoHideAfter = top.autoHideAfter
	}
	return merged
}

func (l activityLayer) resolve() Activity {
	activity := Activity{Show: true, LiveWithin: DefaultLiveWithin, Fade: true, AutoHideAfterDays: DefaultAutoHideAfterDays}
	if l.show != nil {
		activity.Show = *l.show
	}
	if l.liveWithin != nil {
		activity.LiveWithin = *l.liveWithin
	}
	if l.fade != nil {
		activity.Fade = *l.fade
	}
	if l.autoHideAfter != nil {
		activity.AutoHideAfterDays = *l.autoHideAfter
	}
	return activity
}
