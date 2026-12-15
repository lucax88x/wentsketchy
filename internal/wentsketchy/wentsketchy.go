package wentsketchy

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/clock"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

type Wentsketchy struct {
	Logger               *slog.Logger
	Clock                clock.Clock
	Config               *config.Config
	Sketchybar           sketchybar.API
	Aerospace            aerospace.Aerospace
	Herdr                herdr.API
	aerospaceTreeBuilder aerospace.TreeBuilder
	aerospaceAPI         aerospace.API
	command              *command.Command
}

func NewWentsketchy(
	ctx context.Context,
	logger *slog.Logger,
	clock clock.Clock,
) (*Wentsketchy, error) {
	di := &Wentsketchy{
		Logger: logger,
		Clock:  clock,
	}

	err := initialize(ctx, di)

	if err != nil {
		return nil, fmt.Errorf("init: could not initialize wentsketchy. %w", err)
	}

	return di, nil
}

func initialize(_ context.Context, di *Wentsketchy) error {
	cfg, err := config.ReadYaml()

	if err != nil {
		//nolint:errorlint // no wrap
		return fmt.Errorf("wentsketchy: could not initialize cfg from yaml. %v", err)
	}

	settings.Sketchybar = cfg.Settings()

	di.command = command.NewCommand(di.Logger.With("component", "command"))
	di.aerospaceAPI = aerospace.NewAPI(di.Logger.With("component", "aerospace"), di.command)
	di.aerospaceTreeBuilder = aerospace.NewTreeBuilder(di.Logger.With("component", "aerospace"), di.aerospaceAPI)
	di.Aerospace = aerospace.New(di.Logger.With("component", "aerospace"), di.aerospaceAPI, di.aerospaceTreeBuilder)

	barLogger := di.Logger.With("component", "sketchybar")
	transport, err := sketchybar.NewTransport(barLogger, di.command, os.Getenv)
	if err != nil {
		return fmt.Errorf("wentsketchy: %w", err)
	}
	di.Sketchybar = sketchybar.NewAPIWithTransport(barLogger, transport)
	di.Herdr = herdr.New(cfg.Herdr.Command)

	mainIcon := items.NewMainIconItem()
	date := items.NewDateItem(di.Clock)
	frontApp := items.NewFrontAppItem()
	aerospace := items.NewAerospaceItem(di.Logger.With("component", "aerospace"), di.Aerospace, di.Sketchybar)
	aerospace.SetHelpEnabled(cfg.Aerospace.HelpEnabled())
	battery := items.NewBatteryItem(di.Logger.With("component", "battery"), di.command)
	wifi := items.NewWiFiItem(di.Logger.With("component", "wifi"), di.command)
	bluetooth := items.NewBluetoothItem(di.Logger.With("component", "bluetooth"), di.command)
	audio := items.NewAudioItem(di.Logger.With("component", "audio"), di.command)
	vpn, err := items.NewVPNItem(di.Logger.With("component", "vpn"), di.command, cfg.VPN.Providers)
	if err != nil {
		return fmt.Errorf("wentsketchy: %w", err)
	}
	cpu := items.NewCPUItem(di.Logger.With("component", "cpu"), di.command)
	sensors := items.NewSensorsItem(di.Logger.With("component", "sensors"), di.command)
	herdrItem := items.NewHerdrItem(di.Herdr, di.Sketchybar, cfg.Herdr.VisibleLimit())

	indexed := map[string]items.WentsketchyItem{
		"main_icon": mainIcon,
		"date":      date,
		"front_app": frontApp,
		"aerospace": aerospace,
		"battery":   battery,
		"wifi":      wifi,
		"bluetooth": bluetooth,
		"audio":     audio,
		"controls":  items.NewControlsItem(wifi, bluetooth, audio),
		"vpn":       vpn,
		"cpu":       cpu,
		"sensors":   sensors,
		"herdr":     herdrItem,
	}
	if err := registerAliases(indexed, cfg); err != nil {
		return err
	}

	di.Config = config.NewConfig(
		cfg,
		di.Logger,
		di.Sketchybar,
		indexed,
		items.WentsketchyItems{
			MainIcon:  mainIcon,
			Date:      date,
			FrontApp:  frontApp,
			Aerospace: aerospace,
			Battery:   battery,
			WiFi:      wifi,
			Bluetooth: bluetooth,
			Audio:     audio,
			VPN:       vpn,
			CPU:       cpu,
			Sensors:   sensors,
			Herdr:     herdrItem,
		},
	)

	return nil
}

// registerAliases adds the built-in presets, then the configured aliases, which
// may override a preset but not a regular widget.
func registerAliases(indexed map[string]items.WentsketchyItem, cfg *config.Cfg) error {
	presets := items.AliasPresets()
	aliases := make(map[string]string, len(presets)+len(cfg.Aliases))
	for name, menuItem := range presets {
		aliases[name] = menuItem
	}
	for name, menuItem := range cfg.Aliases {
		if _, taken := indexed[name]; taken {
			return fmt.Errorf("wentsketchy: alias %q collides with a built-in widget", name)
		}
		aliases[name] = menuItem
	}
	for name, menuItem := range aliases {
		if _, taken := indexed[name]; taken {
			continue
		}
		alias, err := items.NewAliasItem(menuItem)
		if err != nil {
			return fmt.Errorf("wentsketchy: alias %q: %w", name, err)
		}
		indexed[name] = alias
	}
	return nil
}
