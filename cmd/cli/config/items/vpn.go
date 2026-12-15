package items

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
)

const vpnItemName = "vpn"
const vpnSpacerName = "vpn.spacer"
const vpnBracketName = "vpn.bracket"
const vpnStatusDot = "●"

// VPNItem shows one app icon per installed VPN client, with a dot for its tunnel state.
type VPNItem struct {
	logger    *slog.Logger
	command   command.Runner
	installed func(app string) bool
	providers []vpnProvider
}

// NewVPNItem shows the named providers in order; no names means every supported provider.
func NewVPNItem(logger *slog.Logger, runner command.Runner, keys []string) (VPNItem, error) {
	providers, err := selectVPNProviders(keys)
	if err != nil {
		return VPNItem{}, err
	}
	return VPNItem{logger: logger, command: runner, installed: defaultAppInstalled, providers: providers}, nil
}

// App icons render wider than the icon's own padding, so SketchyBar ignores icon.padding_*.
// Insets go on the image and the dot instead. The artwork's transparent margin and the dot's
// side bearing add about two points, so the edges match the other cards' 8-point inset.
const (
	vpnLeadingInset  = 6
	vpnTrailingInset = 7
	vpnGap           = 3
)

func vpnProviderItemName(provider vpnProvider) string {
	return vpnItemName + "." + provider.key
}

func (item VPNItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	script, err := args.BuildEvent()
	if err != nil {
		return batches, fmt.Errorf("vpn: build update event: %w", err)
	}
	providers := slices.Clone(item.providers)
	rtl := rightToLeft(position)
	if rtl {
		// Right-side items are laid out right to left; keep the configured visual order.
		slices.Reverse(providers)
		batches = initWidgetSpacer(batches, vpnSpacerName, position, "on")
	}
	members := make([]string, 0, len(providers))
	for index, provider := range providers {
		menu, err := args.BuildCommand("vpn-menu", provider.key)
		if err != nil {
			return batches, fmt.Errorf("vpn: build menu command: %w", err)
		}
		options := vpnItemOptions(provider, menu)
		// The first visual icon gets the card's leading inset, the last its trailing one.
		// Update recomputes both from the clients that are actually shown.
		if (index == 0) != rtl {
			options.Icon.Background.Image.Padding.Left = pointer(vpnLeadingInset)
		}
		if (index == len(providers)-1) != rtl {
			options.Label.Padding.Right = pointer(vpnTrailingInset)
		}
		name := vpnProviderItemName(provider)
		if index == 0 {
			// One callback refreshes every provider.
			options.Script, options.Updates, options.UpdateFreq = script, "on", pointer(5)
		}
		batches = batch(batches, s("--add", "item", name, position))
		batches = batch(batches, m(s("--set", name), options.ToArgs()))
		members = append(members, name)
	}
	if !rtl {
		batches = initWidgetSpacer(batches, vpnSpacerName, position, "on")
	}
	batches = batch(batches, m(s("--add", "bracket", vpnBracketName), members))
	frame := sketchybar.BracketOptions{Background: metricFrame()}
	batches = batch(batches, m(s("--set", vpnBracketName), frame.ToArgs()))
	return batch(batches, s("--subscribe", members[0], events.SystemWoke, events.DisplayChange)), nil
}

func vpnItemOptions(provider vpnProvider, menu string) sketchybar.ItemOptions {
	return sketchybar.ItemOptions{
		Display: displayActive, ScrollTexts: drawingOff, YOffset: pointer(0),
		Padding:    sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
		Background: sketchybar.BackgroundOptions{Drawing: drawingOff},
		Icon: sketchybar.ItemIconOptions{
			Drawing: "on",
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
			Background: sketchybar.BackgroundOptions{
				Drawing: "on",
				Image: sketchybar.ImageOptions{
					Drawing: "on", Value: "app." + provider.app, Scale: "0.55",
					Padding: sketchybar.PaddingOptions{Left: pointer(vpnGap), Right: pointer(0)},
				},
			},
		},
		Label: sketchybar.ItemLabelOptions{
			Value:   vpnStatusDot,
			Font:    sketchybar.FontOptions{Font: settings.Sketchybar.LabelFont, Kind: "Bold", Size: "8.0"},
			Color:   sketchybar.ColorOptions{Color: vpnStateColor(vpnDisconnected)},
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(vpnGap)},
			YOffset: pointer(-6),
		},
		ClickScript: menu,
	}
}

func vpnStateColor(state vpnState) string {
	if state == vpnConnected {
		return settings.Sketchybar.Palette.Green
	}
	return metricTint(settings.Sketchybar.LabelColor, "66")
}

func (item VPNItem) Update(
	ctx context.Context, batches Batches, _ sketchybar.Position, input *args.In,
) (Batches, error) {
	providers := item.providers
	if input.Name != vpnProviderItemName(providers[0]) && input.Name != vpnProviderItemName(providers[len(providers)-1]) {
		return batches, nil
	}
	if !refreshEvent(input.Event) {
		return batches, nil
	}
	reading, err := item.read(ctx)
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	if err != nil {
		// A failed probe keeps the icon visible but dimmed rather than claiming a state.
		item.logger.WarnContext(ctx, "vpn: reading incomplete", "error", err)
	}
	states, first, last := item.states(reading)
	for index, provider := range providers {
		drawing, leading, trailing := drawingOff, vpnGap, vpnGap
		if states[index] != vpnAbsent {
			drawing = "on"
		}
		// Providers are listed in visual order, so the card's edges follow the visible ones.
		if index == first {
			leading = vpnLeadingInset
		}
		if index == last {
			trailing = vpnTrailingInset
		}
		batches = setLabel(batches, input.Event, vpnProviderItemName(provider), vpnStatusDot,
			"drawing="+drawing, "label.color="+vpnStateColor(states[index]),
			"icon.background.image.padding_left="+strconv.Itoa(leading), "label.padding_right="+strconv.Itoa(trailing))
	}
	spacer := drawingOff
	if first >= 0 {
		spacer = "on"
	}
	return batch(batches, s("--set", vpnSpacerName, "drawing="+spacer)), nil
}

// states resolves each provider's state and the indexes of the first and last visible ones, -1 when none is.
func (item VPNItem) states(reading vpnReading) ([]vpnState, int, int) {
	states := make([]vpnState, len(item.providers))
	first, last := -1, -1
	for index, provider := range item.providers {
		state, known := reading[provider.key]
		if !known && item.installed(provider.app) {
			state = vpnDisconnected
		}
		states[index] = state
		if state == vpnAbsent {
			continue
		}
		last = index
		if first < 0 {
			first = index
		}
	}
	return states, first, last
}

var _ WentsketchyItem = VPNItem{}
