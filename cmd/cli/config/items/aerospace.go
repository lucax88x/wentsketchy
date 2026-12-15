package items

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	aerospace_events "github.com/lucax88x/wentsketchy/internal/aerospace/events"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/utils"
)

type AerospaceItem struct {
	logger     *slog.Logger
	aerospace  aerospace.Aerospace
	sketchybar sketchybar.API

	layout                   *aerospace.Tree
	layoutFocus              string
	repair                   bool
	focusWindow              int
	focusKnown, focusApplied bool
	helpEnabled              bool
	position                 sketchybar.Position
	windowIDs                map[aerospace.WindowID]aerospace.WorkspaceID
}

func NewAerospaceItem(
	logger *slog.Logger,
	aerospace aerospace.Aerospace,
	sketchybarAPI sketchybar.API,
) *AerospaceItem {
	return &AerospaceItem{
		logger:      logger,
		aerospace:   aerospace,
		sketchybar:  sketchybarAPI,
		helpEnabled: true,
		position:    sketchybar.PositionLeft,
		windowIDs:   make(map[int]string),
	}
}

const aerospaceCheckerItemName = "aerospace.checker"
const workspaceItemPrefix = "aerospace.workspace"
const windowItemPrefix = "aerospace.window"
const bracketItemPrefix = "aerospace.bracket"
const spacerItemPrefix = "aerospace.spacer"

const AerospaceName = aerospaceCheckerItemName

func (item *AerospaceItem) Init(
	ctx context.Context,
	position sketchybar.Position,
	batches Batches,
) (Batches, error) {
	item.position = position

	batches = item.applyTree(ctx, batches, position)
	if !item.helpEnabled {
		return batches, nil
	}
	return initAerospaceHelp(batches, position)
}

func (item *AerospaceItem) Update(
	ctx context.Context,
	batches Batches,
	position sketchybar.Position,
	args *args.In,
) (Batches, error) {
	item.position = position

	if !isAerospace(args.Name) {
		return batches, nil
	}
	if item.repair || item.aerospace.GetTree() == nil {
		return item.CheckTree(ctx, batches)
	}

	var err error
	if args.Event == aerospace_events.WorkspaceChange {
		var data aerospace_events.WorkspaceChangeEventInfo
		err := json.Unmarshal([]byte(args.Info), &data)

		if err != nil {
			return batches, fmt.Errorf("aerospace: could not deserialize json for workspace-change. %v", args.Info)
		}

		batches = item.handleWorkspaceChange(ctx, batches, data.Prev, data.Focused)
		item.layoutFocus = data.Focused
	}

	if args.Event == events.SpaceWindowsChange || args.Event == events.DisplayChange {
		batches, err = item.CheckTree(ctx, batches)

		if err != nil {
			return batches, err
		}
	}

	if args.Event == events.FrontAppSwitched {
		batches = item.handleFrontAppSwitched(ctx, batches, args.Info)
		item.focusApplied = false
	}

	return batches, err
}

func (item *AerospaceItem) CheckTree(
	ctx context.Context,
	batches Batches,
) (Batches, error) {
	initial := item.aerospace.GetTree() == nil
	if err := item.aerospace.RefreshTree(ctx); err != nil {
		return batches, err
	}
	if item.repair {
		return item.rebuildTree(ctx, batches)
	}
	if initial {
		return item.applyTree(ctx, batches, item.position), nil
	}
	tree := item.aerospace.GetTree()

	focusedWorkspaceID := item.aerospace.GetFocusedWorkspaceID(ctx)

	if !sameWorkspaceLayout(item.layout, tree) {
		// A restart can introduce or remove workspaces, including empty ones.
		if item.layout != nil && !sameWorkspaceIDs(item.layout, tree) {
			item.repair = true
			return item.rebuildTree(ctx, batches)
		}
		batches = item.reconcileTree(ctx, batches, tree, focusedWorkspaceID)
		item.layout = tree
	}
	if item.layoutFocus != focusedWorkspaceID {
		batches = item.handleWorkspaceChange(ctx, batches, item.layoutFocus, focusedWorkspaceID)
		item.layoutFocus = focusedWorkspaceID
	}
	return item.restoreWindowFocus(batches), nil
}

func (item *AerospaceItem) reconcileTree(ctx context.Context, batches Batches, tree *aerospace.Tree, focusedWorkspaceID string) Batches {
	changedWorkspaces := make(map[aerospace.WorkspaceID]bool)
	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			isFocusedWorkspace := workspace.Workspace == focusedWorkspaceID

			for _, windowID := range workspace.Windows {
				window := tree.IndexedWindows[windowID]

				currentWorkspaceID, found := item.windowIDs[windowID]

				if found {
					if currentWorkspaceID != workspace.Workspace {
						changedWorkspaces[currentWorkspaceID] = true
						changedWorkspaces[workspace.Workspace] = true
						item.windowIDs[windowID] = workspace.Workspace
						item.logger.DebugContext(
							ctx,
							"aerospace: moving item to workspace",
							slog.Int("window.id", window.ID),
							slog.String("window.app", window.App),
							slog.String("workspace.id", workspace.Workspace),
						)
					}
					windowItem := item.windowDisplayOptions(isFocusedWorkspace, monitor.DisplayID)
					batches = batch(batches, m(s("--set", getSketchybarWindowID(windowID)), windowItem.ToArgs()))
				} else {
					changedWorkspaces[workspace.Workspace] = true
					batches, _ = item.addWindowToSketchybar(
						batches,
						item.position,
						isFocusedWorkspace,
						monitor.DisplayID,
						workspace.Workspace,
						window.ID,
						window.App,
					)

					item.logger.DebugContext(
						ctx,
						"aerospace: added item to workspace",
						slog.Int("window.id", window.ID),
						slog.String("window.app", window.App),
						slog.String("workspace.id", workspace.Workspace),
					)
				}
			}
		}
	}

	batches = item.removeMissingWindows(batches, tree, changedWorkspaces)
	batches = item.reconcileWorkspaceLayout(batches, tree)
	return item.reconcileWorkspaceBrackets(batches, tree, focusedWorkspaceID, changedWorkspaces)
}

func (item AerospaceItem) removeMissingWindows(
	batches Batches,
	tree *aerospace.Tree,
	changedWorkspaces map[aerospace.WorkspaceID]bool,
) Batches {
	for windowID, workspaceID := range item.windowIDs {
		_, found := tree.IndexedWindows[windowID]

		if !found {
			changedWorkspaces[workspaceID] = true
			batches = item.removeWindow(batches, windowID)
		}
	}

	return batches
}

func (item AerospaceItem) reconcileWorkspaceBrackets(
	batches Batches,
	tree *aerospace.Tree,
	focusedWorkspaceID string,
	changedWorkspaces map[aerospace.WorkspaceID]bool,
) Batches {
	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			isFocusedWorkspace := workspace.Workspace == focusedWorkspaceID
			if changedWorkspaces[workspace.Workspace] {
				batches = batch(batches, s("--remove", getSketchybarBracketID(workspace.Workspace)))
				windowIDs := make([]string, len(workspace.Windows))
				for i, windowID := range workspace.Windows {
					windowIDs[i] = getSketchybarWindowID(windowID)
				}
				batches = item.addWorkspaceBracket(batches, isFocusedWorkspace, workspace.Workspace, windowIDs)
			} else {
				bracket := item.workspaceBracketOptions(isFocusedWorkspace, len(workspace.Windows))
				batches = batch(batches, m(s("--set", getSketchybarBracketID(workspace.Workspace)), bracket.ToArgs()))
			}
		}
	}
	return batches
}

func (item AerospaceItem) handleFrontAppSwitched(
	ctx context.Context,
	batches Batches,
	windowApp string,
) Batches {
	item.aerospace.SetFocusedApp(windowApp)

	focusedWorkspaceID := item.aerospace.GetFocusedWorkspaceID(ctx)

	batches = item.highlightWindows(batches, focusedWorkspaceID, windowApp)

	return batches
}

func (item AerospaceItem) workspaceToSketchybar(
	isFocusedWorkspace bool,
	displayID int,
	workspaceID string,
) *sketchybar.ItemOptions {
	icon := icons.Workspace[workspaceID]
	if icon == "" {
		icon = workspaceID
	}

	colors := item.getWorkspaceColors(isFocusedWorkspace)

	return &sketchybar.ItemOptions{
		Display: strconv.Itoa(displayID),
		Padding: sketchybar.PaddingOptions{
			Left:  pointer(0),
			Right: pointer(0),
		},
		Background: sketchybar.BackgroundOptions{
			Drawing: "on",
			Color: sketchybar.ColorOptions{
				Color: colors.backgroundColor,
			},
		},
		Icon: sketchybar.ItemIconOptions{
			Value: icon,
			Color: sketchybar.ColorOptions{
				Color: colors.color,
			},
			Padding: sketchybar.PaddingOptions{
				Left:  settings.Sketchybar.Aerospace.Padding,
				Right: settings.Sketchybar.Aerospace.Padding,
			},
		},
		ClickScript: fmt.Sprintf(`aerospace workspace "%s"`, workspaceID),
	}
}

func (item *AerospaceItem) windowToSketchybar(
	isFocusedWorkspace bool,
	displayID int,
	workspaceID aerospace.WorkspaceID,
	windowApp string,
) *sketchybar.ItemOptions {
	icon, hasIcon := icons.LookupApp(windowApp)

	if !hasIcon {
		item.logger.Debug(
			"could not find icon for app",
			slog.String("app", windowApp),
		)
		icon = ""
	}

	windowVisibility := item.getWindowVisibility(isFocusedWorkspace)
	itemOptions := &sketchybar.ItemOptions{
		Drawing: windowVisibility.show,
		Display: strconv.Itoa(displayID),
		Width:   windowVisibility.width,
		Background: sketchybar.BackgroundOptions{
			Drawing: drawingOff,
		},
		Icon: sketchybar.ItemIconOptions{
			Drawing: windowVisibility.show,
			Color: sketchybar.ColorOptions{
				Color: windowVisibility.color,
			},
			Font: sketchybar.FontOptions{
				Font: settings.FontAppIcon,
				Kind: fontStyleRegular,
				Size: "14.0",
			},
			Padding: sketchybar.PaddingOptions{
				Left:  settings.Sketchybar.Aerospace.Padding,
				Right: settings.Sketchybar.Aerospace.Padding,
			},
			Value: icon,
		},
		ClickScript: fmt.Sprintf(`aerospace workspace "%s"`, workspaceID),
	}

	if utils.Equals(windowApp, item.aerospace.GetFocusedApp()) {
		itemOptions.Icon.Color = sketchybar.ColorOptions{
			Color: windowVisibility.focusedColor,
		}
	}

	return itemOptions
}

func getSketchybarWorkspaceID(spaceID aerospace.WorkspaceID) string {
	return fmt.Sprintf("%s.%s", workspaceItemPrefix, spaceID)
}

func getSketchybarWindowID(windowID aerospace.WindowID) string {
	return fmt.Sprintf("%s.%d", windowItemPrefix, windowID)
}

func getSketchybarBracketID(spaceID aerospace.WorkspaceID) string {
	return fmt.Sprintf("%s.%s", bracketItemPrefix, spaceID)
}

func getSketchybarSpacerID(spaceID aerospace.WorkspaceID) string {
	return fmt.Sprintf("%s.%s", spacerItemPrefix, spaceID)
}

func (item *AerospaceItem) removeWindow(batches Batches, windowID aerospace.WindowID) Batches {
	delete(item.windowIDs, windowID)

	batches = batch(batches, s("--remove", getSketchybarWindowID(windowID)))

	return batches
}

func (item *AerospaceItem) addWindowToSketchybar(
	batches Batches,
	position sketchybar.Position,
	isFocusedWorkspace bool,
	displayID int,
	workspaceID aerospace.WorkspaceID,
	windowID aerospace.WindowID,
	windowApp string,
) (Batches, string) {
	windowItem := item.windowToSketchybar(
		isFocusedWorkspace,
		displayID,
		workspaceID,
		windowApp,
	)

	if item.focusKnown {
		windowItem.Icon.Color.Color = windowColor(windowID, item.focusWindow)
	}
	sketchybarWindowID := getSketchybarWindowID(windowID)

	item.windowIDs[windowID] = workspaceID

	batches = batch(batches, s("--add", "item", sketchybarWindowID, position))
	batches = batch(batches, m(s("--set", sketchybarWindowID), windowItem.ToArgs()))

	return batches, sketchybarWindowID
}

type workspaceColors struct {
	backgroundColor string
	color           string
	borderColor     string
}

func (item AerospaceItem) getWorkspaceColors(isFocusedWorkspace bool) workspaceColors {
	backgroundColor := settings.Sketchybar.Aerospace.WorkspaceBackgroundColor
	color := settings.Sketchybar.Aerospace.WorkspaceColor
	borderColor := settings.Sketchybar.Aerospace.WorkspaceBorderColor

	if isFocusedWorkspace {
		backgroundColor = settings.Sketchybar.Aerospace.WorkspaceFocusedBackgroundColor
		color = settings.Sketchybar.Aerospace.WorkspaceFocusedColor
		borderColor = settings.Sketchybar.Aerospace.WorkspaceFocusedBorderColor
	}

	return workspaceColors{
		backgroundColor,
		color,
		borderColor,
	}
}

type windowVisibility struct {
	width        *int
	show         string
	color        string
	focusedColor string
}

func (item AerospaceItem) windowDisplayOptions(isFocusedWorkspace bool, displayID int) sketchybar.ItemOptions {
	visibility := item.getWindowVisibility(isFocusedWorkspace)
	return sketchybar.ItemOptions{
		Drawing: visibility.show,
		Display: strconv.Itoa(displayID),
		Width:   visibility.width,
		Icon: sketchybar.ItemIconOptions{
			Drawing: visibility.show,
		},
	}
}

func (item AerospaceItem) getWindowVisibility(isFocusedWorkspace bool) *windowVisibility {
	width := pointer(32)
	show := "on"
	color := settings.Sketchybar.Aerospace.WindowColor
	focusedColor := settings.Sketchybar.Aerospace.WindowFocusedColor

	if !isFocusedWorkspace {
		width = pointer(0)
		show = drawingOff
	}

	return &windowVisibility{
		width,
		show,
		color,
		focusedColor,
	}
}

func (item AerospaceItem) handleWorkspaceChange(
	_ context.Context,
	batches Batches,
	_ string,
	focusedWorkspaceID string,
) Batches {
	tree := item.aerospace.GetTree()

	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			isFocusedWorkspace := workspace.Workspace == focusedWorkspaceID

			sketchybarWorkspaceID := getSketchybarWorkspaceID(workspace.Workspace)

			colors := item.getWorkspaceColors(isFocusedWorkspace)
			workspaceItem := &sketchybar.ItemOptions{
				Background: sketchybar.BackgroundOptions{
					Color: sketchybar.ColorOptions{
						Color: colors.backgroundColor,
					},
				},
				Icon: sketchybar.ItemIconOptions{
					Color: sketchybar.ColorOptions{
						Color: colors.color,
					},
				},
			}

			batches = batch(batches, m(
				s(
					"--animate",
					sketchybar.AnimationTanh,
					settings.Sketchybar.Aerospace.TransitionTime,
					"--set",
					sketchybarWorkspaceID,
				),
				workspaceItem.ToArgs(),
			))

			sketchybarBracketID := getSketchybarBracketID(workspace.Workspace)
			bracketItem := item.workspaceBracketOptions(isFocusedWorkspace, len(workspace.Windows))

			batches = batch(batches, m(
				s(
					"--animate",
					sketchybar.AnimationTanh,
					settings.Sketchybar.Aerospace.TransitionTime,
					"--set",
					sketchybarBracketID,
				),
				bracketItem.ToArgs(),
			))

			for _, window := range workspace.Windows {
				sketchybarWindowID := getSketchybarWindowID(window)

				windowItem := item.windowDisplayOptions(isFocusedWorkspace, monitor.DisplayID)

				batches = batch(batches, m(
					s(
						"--animate",
						sketchybar.AnimationTanh,
						settings.Sketchybar.Aerospace.TransitionTime,
						"--set",
						sketchybarWindowID,
					),
					windowItem.ToArgs(),
				))
			}
		}
	}
	return batches
}

func (item AerospaceItem) workspaceBracketOptions(isFocusedWorkspace bool, windowCount int) sketchybar.BracketOptions {
	drawing := drawingOff
	// Lined styles mark the focused workspace by its underline alone.
	if isFocusedWorkspace && windowCount > 0 && !settings.Sketchybar.Style.Lined() {
		drawing = "on"
	}
	return sketchybar.BracketOptions{
		Background: withFrameGeometry(sketchybar.BackgroundOptions{
			Drawing: drawing,
			Border: sketchybar.BorderOptions{
				Color: item.getWorkspaceColors(isFocusedWorkspace).borderColor,
			},
		}),
	}
}

func (item *AerospaceItem) addWorkspaceBracket(
	batches Batches,
	isFocusedWorkspace bool,
	workspaceID string,
	sketchybarWindowIDs []string,
) Batches {
	workspaceBracketItem := item.workspaceBracketOptions(isFocusedWorkspace, len(sketchybarWindowIDs))
	// Color animations re-enable SketchyBar backgrounds, so set the transparent fill only on creation.
	workspaceBracketItem.Background.Color.Color = colors.Transparent

	sketchybarSpaceID := getSketchybarWorkspaceID(workspaceID)
	sketchybarBracketID := getSketchybarBracketID(workspaceID)

	batches = batch(batches, m(s(
		"--add",
		"bracket",
		sketchybarBracketID,
		sketchybarSpaceID),
		sketchybarWindowIDs,
	))

	batches = batch(batches, m(s(
		"--set",
		sketchybarBracketID,
	), workspaceBracketItem.ToArgs()))

	return batches
}

func (item *AerospaceItem) addWorkspaceSpacer(
	batches Batches,
	workspaceID string,
	displayID int,
	position sketchybar.Position,
) Batches {
	workspaceSpacerItem := widgetSpacerOptions()
	workspaceSpacerItem.Display = strconv.Itoa(displayID)

	sketchybarSpacerID := getSketchybarSpacerID(workspaceID)
	batches = batch(batches, s(
		"--add",
		"item",
		sketchybarSpacerID,
		position,
	))
	batches = batch(batches, m(s(
		"--set",
		sketchybarSpacerID,
	), workspaceSpacerItem.ToArgs()))

	return batches
}

func (item *AerospaceItem) applyTree(
	ctx context.Context,
	batches Batches,
	position sketchybar.Position,
) Batches {
	tree := item.aerospace.GetTree()
	if tree == nil {
		return batches
	}
	focusedSpaceID := item.aerospace.GetFocusedWorkspaceID(ctx)
	item.layout, item.layoutFocus = tree, focusedSpaceID

	aerospaceSpacerItem := sketchybar.ItemOptions{
		Width: pointer(0), // Ordering anchor; each workspace already owns its trailing gap.
		Background: sketchybar.BackgroundOptions{
			Drawing: drawingOff,
		},
	}

	sketchybarSpacerID := "aerospace.spacer"
	batches = batch(batches, s(
		"--add",
		"item",
		sketchybarSpacerID,
		position,
	))
	batches = batch(batches, m(s(
		"--set",
		sketchybarSpacerID,
	), aerospaceSpacerItem.ToArgs()))

	return item.applyWorkspaces(ctx, batches, tree, focusedSpaceID, position)
}

func (item *AerospaceItem) applyWorkspaces(
	ctx context.Context, batches Batches, tree *aerospace.Tree, focusedSpaceID string, position sketchybar.Position,
) Batches {
	for _, monitor := range tree.Monitors {
		item.logger.DebugContext(ctx, "monitor", slog.Int("monitor", monitor.Monitor))

		for _, workspace := range monitor.Workspaces {
			isFocusedWorkspace := focusedSpaceID == workspace.Workspace

			item.logger.DebugContext(
				ctx,
				"workspace",
				slog.String("workspace", workspace.Workspace),
				slog.Bool("focused", isFocusedWorkspace),
			)

			sketchybarSpaceID := getSketchybarWorkspaceID(workspace.Workspace)
			workspaceSpace := item.workspaceToSketchybar(
				isFocusedWorkspace,
				monitor.DisplayID,
				workspace.Workspace,
			)

			batches = batch(batches, s("--add", "item", sketchybarSpaceID, position))
			batches = batch(batches, m(s("--set", sketchybarSpaceID), workspaceSpace.ToArgs()))

			sketchybarWindowIDs := make([]string, len(workspace.Windows))
			for i, windowID := range workspace.Windows {
				window := tree.IndexedWindows[windowID]

				item.logger.DebugContext(
					ctx,
					"window",
					slog.Int("window", window.ID),
					slog.String("app", window.App),
				)

				var sketchybarWindowID string
				batches, sketchybarWindowID = item.addWindowToSketchybar(
					batches,
					position,
					isFocusedWorkspace,
					monitor.DisplayID,
					workspace.Workspace,
					window.ID,
					window.App,
				)
				sketchybarWindowIDs[i] = sketchybarWindowID
			}

			batches = item.addWorkspaceBracket(batches, isFocusedWorkspace, workspace.Workspace, sketchybarWindowIDs)
			batches = item.addWorkspaceSpacer(batches, workspace.Workspace, monitor.DisplayID, position)
		}
	}

	return item.reconcileWorkspaceLayout(batches, tree)
}

func (item *AerospaceItem) highlightWindows(
	batches Batches,
	workspaceID string,
	app string,
) Batches {
	windowsOfFocusedWorkspace := item.aerospace.WindowsOfWorkspace(workspaceID)

	for _, window := range windowsOfFocusedWorkspace {
		windowItemID := getSketchybarWindowID(window.ID)

		color := settings.Sketchybar.Aerospace.WindowColor
		if utils.Equals(window.App, app) {
			color = settings.Sketchybar.Aerospace.WindowFocusedColor
		}

		windowItem := sketchybar.ItemOptions{
			Icon: sketchybar.ItemIconOptions{
				Color: sketchybar.ColorOptions{
					Color: color,
				},
			},
		}

		batches = batch(batches, m(s(
			"--animate",
			sketchybar.AnimationTanh,
			settings.Sketchybar.Aerospace.TransitionTime,
			"--set",
			windowItemID,
		), windowItem.ToArgs()))
	}

	return batches
}

func isAerospace(name string) bool {
	return name == AerospaceName
}

var _ WentsketchyItem = (*AerospaceItem)(nil)
