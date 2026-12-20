package main

import (
	"context"
	"io"

	"github.com/zion-off/blanc/internal/cli"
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
		tui.WithActivity(tui.ActivitySettings{Show: rt.Config.Activity.Show, LiveWithin: rt.Config.Activity.LiveWithin, Blink: rt.Config.Activity.Blink}),
		tui.WithView(tui.ViewSpec{Name: view.Name, All: view.All, Lists: view.Lists, Maximized: view.Maximized}),
	)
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
