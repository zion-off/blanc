package main

import (
	"context"
	"io"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/tui"
)

type tuiLauncher struct {
	stderr io.Writer
	prefs  tui.Preferences
}

func (l tuiLauncher) Launch(ctx context.Context, rt cli.Runtime, view cli.ViewSpec) error {
	return tui.Run(ctx, rt.Services, rt.Log, l.stderr,
		tui.WithKeyOverrides(rt.Config.Keys),
		tui.WithTheme(rt.Config.Theme),
		tui.WithCorners(rt.Config.Corners),
		tui.WithColors(rt.Config.Colors),
		tui.WithPreferences(l.prefs),
		tui.WithActivity(activitySettings(rt.Config.Activity)),
		tui.WithAutoScroll(tui.AutoScrollSettings{When: rt.Config.AutoScroll.When, Statuses: rt.Config.AutoScroll.Statuses}),
		tui.WithView(tui.ViewSpec{Name: view.Name, All: view.All, Lists: view.Lists, Maximized: view.Maximized}),
	)
}

func activitySettings(a config.Activity) tui.ActivitySettings {
	return tui.ActivitySettings{Show: a.Show, LiveWithin: a.LiveWithin, Fade: a.Fade, AutoHideAfterDays: a.AutoHideAfterDays}
}

type tuiKeys struct{}

func (tuiKeys) Bindings(overrides map[string][]string) []cli.KeyBinding {
	infos := tui.Bindings(overrides)
	bindings := make([]cli.KeyBinding, len(infos))
	for i, info := range infos {
		bindings[i] = cli.KeyBinding{
			Action:      info.Action,
			Description: info.Description,
			Keys:        info.Keys,
			Overridden:  info.Overridden,
		}
	}
	return bindings
}

func (tuiKeys) Actions() []string {
	infos := tui.Bindings(nil)
	actions := make([]string, len(infos))
	for i, info := range infos {
		actions[i] = info.Action
	}
	return actions
}
