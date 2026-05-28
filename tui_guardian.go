package tuiguardian

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	tui "github.com/weave-agent/weave-tui"
	"github.com/weave-agent/weave/sdk"
)

const (
	extensionName = "tui-guardian"

	defaultGuardianProfile = "ask"
	defaultSandboxState    = "off"
	autoGuardianProfile    = "auto"
	yoloGuardianProfile    = "yolo"

	statusKey       = "guardian"
	guardianCommand = "guardian"
	guardianPanelID = "guardian"

	guardianPanelOpenTopic      = "guardian.panel.open"
	guardianProfileCycleKey     = "guardian.profile.cycle"
	guardianProfileCycleKeybind = "shift+tab"
	maxRecentDecisions          = 8
	snapshotTimeout             = time.Second

	approvalAllowOnceOption       = "Allow once"
	approvalAllowSessionOption    = "Allow similar for session"
	approvalAllowProfileOption    = "Add rule to profile"
	approvalDenyOption            = "Deny"
	approvalResolutionReasonAllow = "approved from guardian dialog"
	approvalResolutionReasonDeny  = "denied from guardian dialog"
	ruleScopeExactFileOption      = "This exact file"
	ruleScopeDirectoryOption      = "Files in this directory"
	ruleScopeProjectOption        = "Files under this project"
	ruleScopeExactCommandOption   = "This exact command"
	ruleScopeCommandPrefixOption  = "Commands with this prefix"
	ruleScopeCommandFamilyOption  = "This command family in this directory"
	ruleScopeNetworkHostOption    = "This network host"
	ruleScopeActionTypeOption     = "Any action of this type"

	expansionAllowOnceOption       = "Allow once"
	expansionAllowSessionOption    = "Allow for session"
	expansionAllowProfileOption    = "Add sandbox rule to profile"
	expansionRunUnsandboxedOption  = "Run unsandboxed once"
	expansionDenyOption            = "Deny"
	expansionResolutionReasonAllow = "approved from sandbox expansion dialog"
	expansionResolutionReasonDeny  = "denied from sandbox expansion dialog"
	expansionScopeOnce             = "once"
	expansionScopeSession          = "session"
	expansionScopeProfile          = "profile"
	expansionScopeUnsandboxedOnce  = "unsandboxed_once"
)

type guardianStatus struct {
	profile string
	sandbox string
}

// TUIGuardian is the TUI UI surface for guardian and sandbox controls.
type TUIGuardian struct {
	mu                        sync.RWMutex
	dialogMu                  sync.Mutex
	api                       tui.TUIExtAPI
	bus                       sdk.Bus
	status                    guardianStatus
	grants                    []sdk.GuardianGrant
	overlays                  []sdk.GuardianPolicyOverlay
	profiles                  []string
	decisions                 []sdk.GuardianDecision
	panelCursor               int
	allowUnsandboxedExpansion bool
}

type sandboxExtensionConfig struct {
	AllowUnsandboxedFallback *bool `json:"allow_unsandboxed_fallback"`
}

//nolint:gochecknoinits // SDK extension registration is intentionally performed at package load time.
func init() {
	defaultGuardian := New()
	configureDefaultGuardian := func(cfg sdk.Config) (*TUIGuardian, error) {
		if err := defaultGuardian.applyConfig(cfg); err != nil {
			return nil, err
		}

		return defaultGuardian, nil
	}

	sdk.RegisterUIExtension(extensionName, func(cfg sdk.Config, _ sdk.PreferenceReader, _ struct{}) (sdk.UIExtension, error) {
		guardian, err := configureDefaultGuardian(cfg)
		if err != nil {
			return nil, err
		}

		return guardian, nil
	})
	tui.RegisterTUIExtension(extensionName, func(cfg sdk.Config, _ sdk.PreferenceReader, _ struct{}) (tui.TUIExtension, error) {
		guardian, err := configureDefaultGuardian(cfg)
		if err != nil {
			return nil, err
		}

		return guardian, nil
	})
}

// New returns a guardian UI extension with conservative initial status.
func New() *TUIGuardian {
	return &TUIGuardian{
		status: guardianStatus{
			profile: defaultGuardianProfile,
			sandbox: defaultSandboxState,
		},
		profiles:                  defaultGuardianProfiles(),
		allowUnsandboxedExpansion: true,
	}
}

func newGuardianFromConfig(cfg sdk.Config) (*TUIGuardian, error) {
	guardian := New()
	if err := guardian.applyConfig(cfg); err != nil {
		return nil, err
	}

	return guardian, nil
}

func (g *TUIGuardian) applyConfig(cfg sdk.Config) error {
	var sandboxCfg sandboxExtensionConfig
	if err := sdk.ConfigOrDefault(cfg).ExtensionConfig("sandbox", "", &sandboxCfg); err != nil {
		return fmt.Errorf("sandbox config: %w", err)
	}

	allowUnsandboxedExpansion := true
	if sandboxCfg.AllowUnsandboxedFallback != nil {
		allowUnsandboxedExpansion = *sandboxCfg.AllowUnsandboxedFallback
	}

	g.mu.Lock()
	g.allowUnsandboxedExpansion = allowUnsandboxedExpansion
	g.mu.Unlock()

	return nil
}

// Name returns the extension name used by SDK UI extension discovery.
func (g *TUIGuardian) Name() string { return extensionName }

// Register wires the initial guardian status pill into the TUI.
func (g *TUIGuardian) Register(ui sdk.UI) {
	ui.SetStatus(statusKey, g.statusText())
	ui.RegisterKeybinding(sdk.Keybinding{
		Name:        guardianProfileCycleKey,
		Keys:        []string{guardianProfileCycleKeybind},
		Description: "Cycle Guardian profile",
	})
}

// RegisterTUI wires TUI-specific guardian input handling.
func (g *TUIGuardian) RegisterTUI(api tui.TUIExtAPI) {
	g.mu.Lock()
	g.api = api
	g.mu.Unlock()

	api.OnTerminalInput(func(ev tui.KeyEvent) {
		if !isShiftTabEvent(ev) {
			return
		}

		if api.PanelVisible(guardianPanelID) {
			return
		}

		g.cycleProfile()
	})

	g.mu.RLock()
	bus := g.bus
	g.mu.RUnlock()

	if bus != nil {
		bus.Publish(sdk.NewEvent(sdk.SandboxStatusRequestTopic, nil))
	}
}

// RegisterWithBus updates cached initial state from typed guardian and sandbox
// registration/status events.
func (g *TUIGuardian) RegisterWithBus(ui sdk.UI, bus sdk.Bus) {
	g.mu.Lock()
	g.bus = bus
	g.mu.Unlock()

	ui.RegisterCommand(guardianCommand, g.guardianCommandHandler(ui, bus))

	bus.On(guardianPanelOpenTopic, func(sdk.Event) error {
		g.openGuardianPanel(bus)

		return nil
	})

	bus.On(sdk.GuardianApprovalRequestTopic, func(ev sdk.Event) error {
		go g.handleGuardianApproval(ui, bus, ev)
		return nil
	})

	bus.On(sdk.SandboxExpansionRequestTopic, func(ev sdk.Event) error {
		go g.handleSandboxExpansion(ui, bus, ev)
		return nil
	})

	bus.On(sdk.GuardianRegisteredTopic, func(ev sdk.Event) error {
		guardian, ok := ev.Payload.(sdk.Guardian)
		if !ok {
			return nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), snapshotTimeout)
		defer cancel()

		snapshot, err := guardian.Snapshot(ctx)
		if err != nil {
			return fmt.Errorf("guardian snapshot: %w", err)
		}

		g.setProfile(snapshot.CurrentProfile)
		g.setProfiles(snapshot.Profiles)
		g.setGrants(snapshot.Grants)
		g.setOverlays(snapshot.Overlays)
		ui.SetStatus(statusKey, g.statusText())
		g.refreshPanel()

		return nil
	})

	bus.On(sdk.GuardianSnapshotTopic, func(ev sdk.Event) error {
		snapshot, ok := ev.Payload.(sdk.GuardianSnapshot)
		if !ok {
			return nil
		}

		g.setProfile(snapshot.CurrentProfile)
		g.setProfiles(snapshot.Profiles)
		g.setGrants(snapshot.Grants)
		g.setOverlays(snapshot.Overlays)
		ui.SetStatus(statusKey, g.statusText())
		g.refreshPanel()

		return nil
	})

	bus.On(sdk.GuardianProfileChangeTopic, func(ev sdk.Event) error {
		change, ok := ev.Payload.(sdk.GuardianProfileChange)
		if !ok || change.CurrentProfile == "" {
			return nil
		}

		previous := safeDisplay(change.PreviousProfile)
		if previous == "" {
			previous = g.currentProfile()
		}

		g.addProfile(change.CurrentProfile)
		g.setProfile(change.CurrentProfile)
		ui.SetStatus(statusKey, g.statusText())
		g.refreshPanel()
		ui.NotifyTyped(profileChangeNotification(previous, change.CurrentProfile), sdk.NotifyInfo)

		return nil
	})

	bus.On(sdk.GuardianDecisionTopic, func(ev sdk.Event) error {
		decision, ok := ev.Payload.(sdk.GuardianDecision)
		if !ok {
			return nil
		}

		g.addDecision(decision)

		if message, level, ok := decisionNotification(decision); ok {
			ui.NotifyTyped(message, level)
		}

		g.refreshPanel()

		return nil
	})

	bus.On(sdk.SandboxRegisteredTopic, func(ev sdk.Event) error {
		sandboxer, ok := ev.Payload.(sdk.Sandboxer)
		if !ok {
			return nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		status, err := sandboxer.Status(ctx)
		if err != nil {
			return fmt.Errorf("sandbox status: %w", err)
		}

		g.setSandbox(sandboxStatusLabel(status))
		ui.SetStatus(statusKey, g.statusText())
		g.refreshPanel()

		return nil
	})

	bus.On(sdk.SandboxStatusTopic, func(ev sdk.Event) error {
		status, ok := ev.Payload.(sdk.SandboxStatus)
		if !ok {
			return nil
		}

		g.setSandbox(sandboxStatusLabel(status))
		ui.SetStatus(statusKey, g.statusText())
		g.refreshPanel()

		return nil
	})

	bus.On(sdk.SandboxExpansionResolutionTopic, func(ev sdk.Event) error {
		resolution, ok := ev.Payload.(sdk.SandboxExpansionResolution)
		if !ok {
			return nil
		}

		if message, level, ok := expansionResolutionNotification(resolution); ok {
			ui.NotifyTyped(message, level)
		}

		return nil
	})

	bus.Publish(sdk.NewEvent(sdk.SandboxStatusRequestTopic, nil))
}

func (g *TUIGuardian) guardianCommandHandler(ui sdk.UI, bus sdk.Bus) func(string) error {
	return func(args string) error {
		fields := strings.Fields(args)
		if len(fields) == 0 {
			g.openGuardianPanel(bus)
			ui.NotifyTyped(g.summaryText(), sdk.NotifyInfo)

			return nil
		}

		switch fields[0] {
		case "profile":
			if len(fields) != 2 {
				return errors.New("usage: /guardian profile <name>")
			}

			profile := fields[1]
			if !g.isKnownProfile(profile) {
				return fmt.Errorf("unknown guardian profile: %s", safeDisplay(profile))
			}

			previous := g.currentProfile()
			bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
				PreviousProfile: previous,
				CurrentProfile:  profile,
			}))

			return nil
		case "grants":
			bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotRequestTopic, nil))
			ui.NotifyTyped(g.grantsText(), sdk.NotifyInfo)

			return nil
		case "clear-grants":
			bus.Publish(sdk.NewEvent(sdk.GuardianClearGrantsTopic, sdk.GuardianClearGrantsRequest{}))
			g.setGrants(nil)
			g.refreshPanel()
			ui.NotifyTyped("Guardian grants cleared", sdk.NotifyInfo)

			return nil
		default:
			return fmt.Errorf("unknown guardian command: %s", fields[0])
		}
	}
}

func (g *TUIGuardian) openGuardianPanel(bus sdk.Bus) {
	g.showPanel()
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotRequestTopic, nil))
}

func (g *TUIGuardian) showPanel() {
	g.mu.RLock()
	api := g.api
	g.mu.RUnlock()

	if api == nil {
		return
	}

	api.ShowPanel(tui.PanelConfig{
		ID:        guardianPanelID,
		Title:     "Guardian",
		Placement: tui.AsOverlay,
		Blocking:  true,
		Width:     76,
		Height:    18,
	}, &guardianPanelDrawer{guardian: g, theme: api.Theme()})
	api.RequestRedraw()
}

func (g *TUIGuardian) refreshPanel() {
	g.mu.RLock()
	api := g.api
	visible := api != nil && api.PanelVisible(guardianPanelID)

	g.mu.RUnlock()

	if visible {
		g.showPanel()
	}
}

type guardianPanelDrawer struct {
	guardian     *TUIGuardian
	theme        sdk.ThemeInfo
	scrollOffset int
}

type panelItemKind int

const (
	itemProfile panelItemKind = iota
	itemOverlay
	itemGrant
	itemDecision
)

type panelItem struct {
	kind    panelItemKind
	label   string
	profile string
}

type panelRenderRow struct {
	text      string
	itemIndex int
}

func (d *guardianPanelDrawer) buildItems() []panelItem {
	items := d.panelItems()
	d.clampCursor(len(items))

	return items
}

func (d *guardianPanelDrawer) panelItems() []panelItem {
	if d.guardian == nil {
		d.setPanelCursor(0)

		return nil
	}

	d.guardian.mu.RLock()
	profiles := d.guardian.knownProfilesLocked()
	overlays := append([]sdk.GuardianPolicyOverlay(nil), d.guardian.overlays...)
	grants := append([]sdk.GuardianGrant(nil), d.guardian.grants...)
	decisions := append([]sdk.GuardianDecision(nil), d.guardian.decisions...)
	d.guardian.mu.RUnlock()

	items := make([]panelItem, 0, len(profiles)+len(overlays)+len(grants)+len(decisions))
	for _, overlay := range overlays {
		label := overlayPanelLabel(overlay)
		if label == "" {
			continue
		}

		items = append(items, panelItem{kind: itemOverlay, label: label})
	}

	for _, profile := range profiles {
		label := safeDisplay(profile)
		if label == "" {
			continue
		}

		items = append(items, panelItem{kind: itemProfile, label: label, profile: label})
	}

	for _, grant := range grants {
		items = append(items, panelItem{kind: itemGrant, label: grantLabel(grant)})
	}

	for _, decision := range decisions {
		items = append(items, panelItem{kind: itemDecision, label: decisionLabel(decision)})
	}

	return items
}

func (d *guardianPanelDrawer) clampCursor(itemCount int) {
	cursor := d.panelCursor()
	if itemCount == 0 {
		d.setPanelCursor(0)
		d.scrollOffset = 0

		return
	}

	if cursor < 0 {
		cursor = 0
	}

	if cursor >= itemCount {
		cursor = itemCount - 1
	}

	if d.scrollOffset < 0 {
		d.scrollOffset = 0
	}

	if d.scrollOffset >= itemCount {
		d.scrollOffset = itemCount - 1
	}

	d.setPanelCursor(cursor)
}

func (d *guardianPanelDrawer) moveCursor(delta int) {
	items := d.buildItems()
	if len(items) == 0 {
		d.setPanelCursor(0)

		return
	}

	cursor := (d.panelCursor() + delta) % len(items)
	if cursor < 0 {
		cursor += len(items)
	}

	d.setPanelCursor(cursor)
}

func (d *guardianPanelDrawer) selectedItem() (panelItem, bool) {
	items := d.buildItems()
	cursor := d.panelCursor()

	if len(items) == 0 || cursor < 0 || cursor >= len(items) {
		return panelItem{}, false
	}

	return items[cursor], true
}

func (d *guardianPanelDrawer) footerHint() string {
	item, ok := d.selectedItem()
	if ok && item.kind == itemProfile {
		return "up/down navigate · Enter select profile · q close"
	}

	return "up/down navigate · q close"
}

func (d *guardianPanelDrawer) renderRows() []panelRenderRow {
	items := d.buildItems()

	currentProfile := d.guardian.currentProfile()
	currentSandbox := d.guardian.currentSandbox()
	rows := []panelRenderRow{
		{text: "Guardian", itemIndex: -1},
		{text: "Profile: " + d.warningText(currentProfile, currentProfile == yoloGuardianProfile), itemIndex: -1},
		{text: "Sandbox: " + d.warningText(currentSandbox, currentSandbox == defaultSandboxState), itemIndex: -1},
		{text: "", itemIndex: -1},
	}

	hasOverlays := false

	for _, item := range items {
		if item.kind == itemOverlay {
			hasOverlays = true
			break
		}
	}

	if hasOverlays {
		rows = d.appendSection(rows, items, "Active overlays:", itemOverlay)
		rows = append(rows, panelRenderRow{text: "", itemIndex: -1})
	}

	rows = d.appendSection(rows, items, "Profiles:", itemProfile)
	rows = append(rows, panelRenderRow{text: "", itemIndex: -1})
	rows = d.appendSection(rows, items, "Session grants:", itemGrant)
	rows = append(rows, panelRenderRow{text: "", itemIndex: -1})
	rows = d.appendSection(rows, items, "Recent decisions:", itemDecision)

	return rows
}

func (d *guardianPanelDrawer) appendSection(rows []panelRenderRow, items []panelItem, title string, kind panelItemKind) []panelRenderRow {
	rows = append(rows, panelRenderRow{text: title, itemIndex: -1})
	added := false

	for itemIndex, item := range items {
		if item.kind != kind {
			continue
		}

		rows = append(rows, panelRenderRow{text: d.itemLine(itemIndex, item, d.panelCursor()), itemIndex: itemIndex})
		added = true
	}

	if !added {
		rows = append(rows, panelRenderRow{text: "  none", itemIndex: -1})
	}

	return rows
}

func (d *guardianPanelDrawer) itemLine(index int, item panelItem, cursor int) string {
	marker := " "
	if index == cursor {
		marker = ">"
	}

	label := item.label
	if item.kind == itemProfile {
		if label == d.guardian.currentProfile() {
			label = "* " + label
		}

		label = d.warningText(label, item.profile == yoloGuardianProfile)
	}

	return marker + " " + label
}

func (d *guardianPanelDrawer) warningText(value string, warning bool) string {
	return warningStatusValue(value, warning, d.theme)
}

func overlayPanelLabel(overlay sdk.GuardianPolicyOverlay) string {
	label := overlayStatusLabel(overlay)
	if label == "" {
		return ""
	}

	parts := []string{label}
	if overlay.Description != "" && overlay.Description != label {
		parts = append(parts, "- "+overlay.Description)
	}

	if overlay.Source != "" {
		parts = append(parts, "(source: "+overlay.Source+")")
	}

	if overlay.OverrideHardBlocks {
		parts = append(parts, "(overrides hard blocks)")
	}

	return strings.Join(parts, " ")
}

func (d *guardianPanelDrawer) updateScrollOffset(rows []panelRenderRow, height int) {
	if height <= 0 || len(rows) <= height {
		d.scrollOffset = 0

		return
	}

	cursorRow := 0
	cursor := d.panelCursor()

	for i, row := range rows {
		if row.itemIndex == cursor {
			cursorRow = i
			break
		}
	}

	if cursorRow < height {
		d.scrollOffset = 0

		return
	}

	offset := cursorRow - height/2
	maxOffset := len(rows) - height

	if offset < 0 {
		offset = 0
	}

	if offset > maxOffset {
		offset = maxOffset
	}

	d.scrollOffset = offset
}

func (d *guardianPanelDrawer) panelCursor() int {
	if d.guardian == nil {
		return 0
	}

	return d.guardian.currentPanelCursor()
}

func (d *guardianPanelDrawer) setPanelCursor(cursor int) {
	if d.guardian != nil {
		d.guardian.setPanelCursor(cursor)
	}
}

func (d *guardianPanelDrawer) Draw(scr uv.Screen, area uv.Rectangle) {
	if area.Dx() <= 0 || area.Dy() <= 0 {
		return
	}

	rows := d.renderRows()

	bodyHeight := max(area.Dy()-1, 0)

	d.updateScrollOffset(rows, bodyHeight)

	for i := range bodyHeight {
		rowIndex := d.scrollOffset + i
		if rowIndex >= len(rows) {
			break
		}

		uv.NewStyledString(truncateStyled(rows[rowIndex].text, area.Dx())).Draw(scr, uv.Rect(area.Min.X, area.Min.Y+i, area.Dx(), 1))
	}

	footerY := area.Min.Y + area.Dy() - 1
	uv.NewStyledString(truncate(d.footerHint(), area.Dx())).Draw(scr, uv.Rect(area.Min.X, footerY, area.Dx(), 1))
}

func (d *guardianPanelDrawer) Update(msg tea.Msg) (tui.PanelDrawer, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return d, nil
	}

	key := keyMsg.Keystroke()
	switch key {
	case "up":
		d.moveCursor(-1)
	case "down":
		d.moveCursor(1)
	case "enter":
		if item, ok := d.selectedItem(); ok && item.kind == itemProfile {
			d.guardian.selectProfile(item.profile)
			d.guardian.hidePanel()
		}
	case "q", "esc":
		d.guardian.hidePanel()
	case "r":
		d.guardian.mu.RLock()
		bus := d.guardian.bus
		d.guardian.mu.RUnlock()

		if bus != nil {
			bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotRequestTopic, nil))
		}
	case "c":
		d.guardian.clearGrantsFromPanel()
	}

	return d, nil
}

func (d *guardianPanelDrawer) Handles(msg tea.Msg) bool {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false
	}

	key := keyMsg.Keystroke()

	switch key {
	case "up", "down", "enter", "q", "esc", "r", "c":
		return true
	default:
		return false
	}
}

func (g *TUIGuardian) handleSandboxExpansion(ui sdk.UI, bus sdk.Bus, ev sdk.Event) {
	payload, ok := ev.Payload.(sdk.SandboxExpansionRequest)
	if !ok {
		return
	}

	if !isValidSandboxExpansionRequest(payload) {
		if payload.ID != "" {
			publishSandboxExpansionResolution(bus, payload, sdk.SandboxExpansionResolution{
				State:  sdk.SandboxExpansionDenied,
				Reason: "denied invalid sandbox expansion request",
			})
		}

		return
	}

	items := []string{
		expansionAllowOnceOption,
		expansionAllowSessionOption,
		expansionAllowProfileOption,
		expansionDenyOption,
	}
	if g.unsandboxedExpansionAllowed() {
		items = append(items[:3], expansionRunUnsandboxedOption, expansionDenyOption)
	}

	g.dialogMu.Lock()
	defer g.dialogMu.Unlock()

	idx, err := ui.Select(g.formatSandboxExpansionTitle(payload), items, sdk.WithKeepContent())
	if err != nil {
		publishSandboxExpansionResolution(bus, payload, sdk.SandboxExpansionResolution{
			State:  sdk.SandboxExpansionDenied,
			Reason: fmt.Sprintf("%s: %v", expansionResolutionReasonDeny, err),
		})

		return
	}

	switch idx {
	case 0:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(expansionScopeOnce))
	case 1:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(expansionScopeSession))
	case 2:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(expansionScopeProfile))
	case 3:
		if !g.unsandboxedExpansionAllowed() {
			publishSandboxExpansionResolution(bus, payload, sdk.SandboxExpansionResolution{
				State:  sdk.SandboxExpansionDenied,
				Reason: expansionResolutionReasonDeny,
			})

			return
		}

		resolution := allowedSandboxExpansionResolution(expansionScopeUnsandboxedOnce)
		resolution.Metadata["run_unsandboxed"] = true
		publishSandboxExpansionResolution(bus, payload, resolution)
	default:
		publishSandboxExpansionResolution(bus, payload, sdk.SandboxExpansionResolution{
			State:  sdk.SandboxExpansionDenied,
			Reason: expansionResolutionReasonDeny,
		})
	}
}

func (g *TUIGuardian) unsandboxedExpansionAllowed() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return g.allowUnsandboxedExpansion
}

func (g *TUIGuardian) isKnownProfile(profile string) bool {
	profile = safeDisplay(profile)
	if profile == "" {
		return false
	}

	g.mu.RLock()
	defer g.mu.RUnlock()

	return slices.Contains(g.knownProfilesLocked(), profile)
}

func (g *TUIGuardian) addProfile(profile string) {
	profile = safeDisplay(profile)
	if profile == "" || g.isKnownProfile(profile) {
		return
	}

	g.mu.Lock()
	if len(g.profiles) == 0 {
		g.profiles = defaultGuardianProfiles()
	}

	g.profiles = append(g.profiles, profile)
	sortCustomProfiles(g.profiles)
	g.mu.Unlock()
}

func (g *TUIGuardian) handleGuardianApproval(ui sdk.UI, bus sdk.Bus, ev sdk.Event) {
	payload, ok := ev.Payload.(sdk.GuardianApprovalRequest)
	if !ok {
		return
	}

	approval := payload.Approval
	if !isValidGuardianApproval(approval) {
		if approval.ID != "" && approval.DecisionID != "" {
			publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
				Action: sdk.GuardianResolutionDeny,
				Reason: "denied invalid guardian approval request",
			})
		}

		return
	}

	items, resolutions := guardianApprovalOptions(approval)

	g.dialogMu.Lock()
	defer g.dialogMu.Unlock()

	idx, err := ui.Select(formatGuardianApprovalTitle(approval), items, sdk.WithKeepContent())
	if err != nil {
		publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionDeny,
			Reason: fmt.Sprintf("%s: %v", approvalResolutionReasonDeny, err),
		})

		return
	}

	if idx < 0 || idx >= len(resolutions) {
		idx = len(resolutions) - 1
	}

	resolution := resolutions[idx]
	if resolution.Action == sdk.GuardianResolutionAllow && resolution.Scope == sdk.GuardianGrantScopeProfile {
		ruleScopeOptions := guardianProfileRuleScopeOptions(approval.Request)
		ruleScopeItems := guardianProfileRuleScopeOptionLabels(ruleScopeOptions)

		ruleScopeIdx, err := ui.Select(formatGuardianProfileRuleScopeTitle(approval, g.currentProfile()), ruleScopeItems, sdk.WithKeepContent())
		if err != nil {
			publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
				Action: sdk.GuardianResolutionDeny,
				Reason: fmt.Sprintf("%s: %v", approvalResolutionReasonDeny, err),
			})

			return
		}

		if ruleScopeIdx < 0 || ruleScopeIdx >= len(ruleScopeOptions) {
			publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
				Action: sdk.GuardianResolutionDeny,
				Reason: approvalResolutionReasonDeny,
			})

			return
		}

		resolution.RuleScope = ruleScopeOptions[ruleScopeIdx].scope
	}

	publishGuardianApprovalResolution(bus, approval, resolution)
}

func isValidGuardianApproval(approval sdk.GuardianApproval) bool {
	return approval.ID != "" && approval.DecisionID != "" && approval.Request.ID != ""
}

func isValidSandboxExpansionRequest(req sdk.SandboxExpansionRequest) bool {
	if req.ID == "" {
		return false
	}

	hasExpansionTarget := len(req.Filesystem) > 0 || len(req.Network) > 0 ||
		strings.TrimSpace(req.Command) != "" || strings.TrimSpace(req.WorkingDir) != ""
	if !hasExpansionTarget {
		return false
	}

	for _, fs := range req.Filesystem {
		if strings.TrimSpace(fs.Path) == "" || !isValidSandboxFilesystemAccess(fs.Access) {
			return false
		}
	}

	for _, network := range req.Network {
		if !isValidSandboxNetworkAccess(network.Access) {
			return false
		}

		if strings.TrimSpace(network.Host) == "" && len(network.Ports) == 0 {
			return false
		}

		for _, port := range network.Ports {
			if strings.TrimSpace(port) == "" {
				return false
			}
		}
	}

	return true
}

func isValidSandboxFilesystemAccess(access sdk.SandboxFilesystemAccess) bool {
	switch access {
	case sdk.SandboxFilesystemRead, sdk.SandboxFilesystemWrite, sdk.SandboxFilesystemReadWrite:
		return true
	default:
		return false
	}
}

func isValidSandboxNetworkAccess(access sdk.SandboxNetworkAccess) bool {
	switch access {
	case sdk.SandboxNetworkConnect, sdk.SandboxNetworkListen:
		return true
	default:
		return false
	}
}

func guardianApprovalOptions(approval sdk.GuardianApproval) ([]string, []sdk.GuardianResolution) {
	allowedScopes := allowedGuardianScopes(approval.AllowedScopes)
	items := make([]string, 0, len(allowedScopes)+1)
	resolutions := make([]sdk.GuardianResolution, 0, len(allowedScopes)+1)

	for _, scope := range []sdk.GuardianGrantScope{
		sdk.GuardianGrantScopeOnce,
		sdk.GuardianGrantScopeSession,
		sdk.GuardianGrantScopeProfile,
	} {
		if !allowedScopes[scope] {
			continue
		}

		items = append(items, approvalOptionLabel(scope))
		resolutions = append(resolutions, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionAllow,
			Scope:  scope,
			Reason: approvalResolutionReasonAllow,
		})
	}

	items = append(items, approvalDenyOption)
	resolutions = append(resolutions, sdk.GuardianResolution{
		Action: sdk.GuardianResolutionDeny,
		Reason: approvalResolutionReasonDeny,
	})

	return items, resolutions
}

func allowedGuardianScopes(scopes []sdk.GuardianGrantScope) map[sdk.GuardianGrantScope]bool {
	if len(scopes) == 0 {
		return map[sdk.GuardianGrantScope]bool{
			sdk.GuardianGrantScopeOnce:    true,
			sdk.GuardianGrantScopeSession: true,
			sdk.GuardianGrantScopeProfile: true,
		}
	}

	allowed := make(map[sdk.GuardianGrantScope]bool, len(scopes))
	for _, scope := range scopes {
		switch scope {
		case sdk.GuardianGrantScopeOnce, sdk.GuardianGrantScopeSession, sdk.GuardianGrantScopeProfile:
			allowed[scope] = true
		}
	}

	return allowed
}

func approvalOptionLabel(scope sdk.GuardianGrantScope) string {
	switch scope {
	case sdk.GuardianGrantScopeOnce:
		return approvalAllowOnceOption
	case sdk.GuardianGrantScopeSession:
		return approvalAllowSessionOption
	case sdk.GuardianGrantScopeProfile:
		return approvalAllowProfileOption
	default:
		return ""
	}
}

type guardianProfileRuleScopeOption struct {
	label string
	scope sdk.GuardianProfileRuleScope
}

var actionTypeGuardianRuleScopeOption = guardianProfileRuleScopeOption{
	label: ruleScopeActionTypeOption,
	scope: sdk.GuardianProfileRuleScopeActionType,
}

func guardianProfileRuleScopeOptions(req sdk.GuardianRequest) []guardianProfileRuleScopeOption {
	var options []guardianProfileRuleScopeOption

	switch req.Action {
	case sdk.GuardianActionExec:
		options = commandGuardianRuleScopeOptions(req)
	case sdk.GuardianActionNetwork:
		options = networkGuardianRuleScopeOptions(req)
	case sdk.GuardianActionRead, sdk.GuardianActionWrite, sdk.GuardianActionDelete:
		if req.Path != "" || req.WorkingDir != "" {
			options = fileGuardianRuleScopeOptions(req)
		}
	default:
		switch {
		case req.Command != "":
			options = commandGuardianRuleScopeOptions(req)
		case req.Path != "":
			options = fileGuardianRuleScopeOptions(req)
		}
	}

	if len(options) == 0 {
		return []guardianProfileRuleScopeOption{actionTypeGuardianRuleScopeOption}
	}

	return options
}

func fileGuardianRuleScopeOptions(req sdk.GuardianRequest) []guardianProfileRuleScopeOption {
	options := make([]guardianProfileRuleScopeOption, 0, 4)
	path := safeDisplay(req.Path)
	workingDir := safeDisplay(req.WorkingDir)

	if path != "" {
		options = append(options, guardianProfileRuleScopeOption{
			label: ruleScopeExactFileOption,
			scope: sdk.GuardianProfileRuleScopeExactFile,
		})

		if dir := filepath.Dir(path); dir != "." && dir != "" {
			options = append(options, guardianProfileRuleScopeOption{
				label: ruleScopeDirectoryOption,
				scope: sdk.GuardianProfileRuleScopeDirectory,
			})
		}
	}

	if workingDir != "" {
		options = append(options, guardianProfileRuleScopeOption{
			label: ruleScopeProjectOption,
			scope: sdk.GuardianProfileRuleScopeProject,
		})
	}

	options = append(options, actionTypeGuardianRuleScopeOption)

	return options
}

func commandGuardianRuleScopeOptions(req sdk.GuardianRequest) []guardianProfileRuleScopeOption {
	command := safeDisplay(req.Command)
	if command == "" {
		return []guardianProfileRuleScopeOption{actionTypeGuardianRuleScopeOption}
	}

	options := []guardianProfileRuleScopeOption{
		{
			label: ruleScopeExactCommandOption,
			scope: sdk.GuardianProfileRuleScopeExactCommand,
		},
		{
			label: ruleScopeCommandPrefixOption,
			scope: sdk.GuardianProfileRuleScopeCommandPrefix,
		},
	}

	if safeDisplay(req.WorkingDir) != "" {
		options = append(options, guardianProfileRuleScopeOption{
			label: ruleScopeCommandFamilyOption,
			scope: sdk.GuardianProfileRuleScopeCommandFamily,
		})
	}

	options = append(options, actionTypeGuardianRuleScopeOption)

	return options
}

func networkGuardianRuleScopeOptions(req sdk.GuardianRequest) []guardianProfileRuleScopeOption {
	host := guardianRequestHost(req)
	if host == "" {
		return []guardianProfileRuleScopeOption{actionTypeGuardianRuleScopeOption}
	}

	return []guardianProfileRuleScopeOption{
		{
			label: ruleScopeNetworkHostOption,
			scope: sdk.GuardianProfileRuleScopeNetworkHost,
		},
		actionTypeGuardianRuleScopeOption,
	}
}

func guardianProfileRuleScopeOptionLabels(options []guardianProfileRuleScopeOption) []string {
	labels := make([]string, 0, len(options))
	for _, option := range options {
		labels = append(labels, option.label)
	}

	return labels
}

func guardianRequestHost(req sdk.GuardianRequest) string {
	for _, value := range []string{
		req.Path,
		metadataString(req.Metadata, "host", "hostname", "domain", "url", "uri", "endpoint", "target", "http.host"),
	} {
		if host := hostFromGuardianRequestValue(value); host != "" {
			return host
		}
	}

	return ""
}

func hostFromGuardianRequestValue(value string) string {
	value = safeDisplay(value)
	if value == "" {
		return ""
	}

	if parsed, err := url.Parse(value); err == nil && parsed.Host != "" {
		value = parsed.Host
	}

	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}

	value = strings.Trim(value, "[]")
	if value == "" || strings.ContainsAny(value, `/\`) {
		return ""
	}

	return value
}

func allowedSandboxExpansionResolution(scope string) sdk.SandboxExpansionResolution {
	return sdk.SandboxExpansionResolution{
		State:  sdk.SandboxExpansionAllowed,
		Reason: expansionResolutionReasonAllow,
		Metadata: map[string]any{
			"scope": scope,
		},
	}
}

func publishGuardianApprovalResolution(bus sdk.Bus, approval sdk.GuardianApproval, resolution sdk.GuardianResolution) {
	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalResolutionTopic, sdk.GuardianApprovalResolution{
		ApprovalID: approval.ID,
		DecisionID: approval.DecisionID,
		Resolution: resolution,
	}))
}

func publishSandboxExpansionResolution(bus sdk.Bus, req sdk.SandboxExpansionRequest, resolution sdk.SandboxExpansionResolution) {
	if resolution.Metadata == nil {
		resolution.Metadata = make(map[string]any)
	}

	resolution.Metadata["request_id"] = req.ID

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionResolutionTopic, resolution))
}

func formatGuardianApprovalTitle(approval sdk.GuardianApproval) string {
	req := approval.Request
	lines := []string{"Guardian: approve action?", ""}
	lines = append(
		lines,
		"Action: "+safeDisplay(nonEmpty(string(req.Action), string(sdk.GuardianActionUnknown))),
		"Target: "+guardianApprovalTarget(req),
	)

	if approval.Reason != "" {
		lines = append(lines, "Reason: "+safeDisplay(approval.Reason))
	}

	if rule := metadataString(req.Metadata, "rule", "rule_id"); rule != "" {
		lines = append(lines, "Rule: "+rule)
	}

	if risk := metadataString(req.Metadata, "risk", "risk_level"); risk != "" {
		lines = append(lines, "Risk: "+risk)
	}

	if evidence := evidenceSummary(req); evidence != "" {
		lines = append(lines, "Evidence: "+evidence)
	}

	return strings.Join(lines, "\n")
}

func formatGuardianProfileRuleScopeTitle(approval sdk.GuardianApproval, profile string) string {
	req := approval.Request

	lines := []string{
		"Guardian: choose profile rule breadth",
		"",
		"Profile: " + safeDisplay(nonEmpty(profile, defaultGuardianProfile)),
		"Action: " + safeDisplay(nonEmpty(string(req.Action), string(sdk.GuardianActionUnknown))),
		"Target: " + guardianProfileRuleScopeTarget(req),
		"Rule intent: " + approvalAllowProfileOption,
	}
	if origin := guardianProfileRuleScopeOrigin(req); origin != "" {
		lines = append(lines, "Origin: "+origin)
	}

	return strings.Join(lines, "\n")
}

func (g *TUIGuardian) formatSandboxExpansionTitle(req sdk.SandboxExpansionRequest) string {
	lines := []string{"Sandbox: expand containment?", ""}

	lines = append(
		lines,
		"Command: "+nonEmpty(truncate(safeDisplay(req.Command), 120), safeDisplay(req.ID)),
		"Expansion kind: "+sandboxExpansionKind(req),
		"Target: "+sandboxExpansionTarget(req),
	)
	if req.Reason != "" {
		lines = append(lines, "Reason: "+safeDisplay(req.Reason))
	}

	scopes := "once, session, profile"
	if g.unsandboxedExpansionAllowed() {
		scopes += ", unsandboxed once"
	}

	lines = append(lines, "Available scopes: "+scopes)

	return strings.Join(lines, "\n")
}

func guardianApprovalTarget(req sdk.GuardianRequest) string {
	switch {
	case req.Command != "":
		return truncate(safeDisplay(req.Command), 120)
	case req.ToolName != "":
		return safeDisplay(req.ToolName)
	case req.Path != "":
		return safeDisplay(req.Path)
	default:
		return safeDisplay(req.ID)
	}
}

func guardianProfileRuleScopeTarget(req sdk.GuardianRequest) string {
	switch req.Action {
	case sdk.GuardianActionRead, sdk.GuardianActionWrite, sdk.GuardianActionDelete:
		if target := safeDisplay(req.Path); target != "" {
			return target
		}

		if target := safeDisplay(req.WorkingDir); target != "" {
			return target
		}
	case sdk.GuardianActionNetwork:
		if target := guardianRequestHost(req); target != "" {
			return target
		}
	case sdk.GuardianActionExec:
		if target := truncate(safeDisplay(req.Command), 120); target != "" {
			return target
		}
	case sdk.GuardianActionUnknown:
	}

	return guardianApprovalTarget(req)
}

func guardianProfileRuleScopeOrigin(req sdk.GuardianRequest) string {
	switch req.Action {
	case sdk.GuardianActionRead, sdk.GuardianActionWrite, sdk.GuardianActionDelete, sdk.GuardianActionNetwork:
		if origin := truncate(safeDisplay(req.Command), 120); origin != "" && origin != guardianProfileRuleScopeTarget(req) {
			return origin
		}
	case sdk.GuardianActionExec, sdk.GuardianActionUnknown:
	}

	return ""
}

func sandboxExpansionKind(req sdk.SandboxExpansionRequest) string {
	kinds := make([]string, 0, 2)
	if len(req.Filesystem) > 0 {
		kinds = append(kinds, "filesystem")
	}

	if len(req.Network) > 0 {
		kinds = append(kinds, "network")
	}

	if len(kinds) == 0 {
		return "command"
	}

	return strings.Join(kinds, ", ")
}

func sandboxExpansionTarget(req sdk.SandboxExpansionRequest) string {
	parts := make([]string, 0, len(req.Filesystem)+len(req.Network))
	for _, fs := range req.Filesystem {
		parts = append(parts, safeDisplay(string(fs.Access))+":"+safeDisplay(fs.Path))
	}

	for _, net := range req.Network {
		target := safeDisplay(net.Host)
		if len(net.Ports) > 0 {
			if target != "" {
				target += ":"
			}

			target += safeDisplay(strings.Join(net.Ports, ","))
		}

		if target == "" {
			target = "network"
		}

		parts = append(parts, safeDisplay(string(net.Access))+":"+target)
	}

	if len(parts) == 0 {
		return nonEmpty(truncate(safeDisplay(req.Command), 120), safeDisplay(req.ID))
	}

	return truncate(strings.Join(parts, "; "), 160)
}

func evidenceSummary(req sdk.GuardianRequest) string {
	if evidence := metadataValueSummary(req.Metadata["evidence"]); evidence != "" {
		return truncate(evidence, 160)
	}

	parts := make([]string, 0, 4)
	if req.ToolName != "" {
		parts = append(parts, "tool="+safeDisplay(req.ToolName))
	}

	if req.Path != "" {
		parts = append(parts, "path="+safeDisplay(req.Path))
	}

	if req.WorkingDir != "" {
		parts = append(parts, "cwd="+safeDisplay(req.WorkingDir))
	}

	if req.Description != "" {
		parts = append(parts, "description="+safeDisplay(req.Description))
	}

	return truncate(strings.Join(parts, ", "), 160)
}

func metadataString(metadata map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := metadataValueSummary(metadata[key]); value != "" {
			return value
		}
	}

	return ""
}

func metadataValueSummary(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return safeDisplay(v)
	case []string:
		return safeDisplay(strings.Join(v, ", "))
	case map[string]string:
		parts := make([]string, 0, len(v))
		for _, key := range []string{"command", "tool", "path", "cwd", "target", "reason"} {
			if v[key] != "" {
				parts = append(parts, key+"="+safeDisplay(v[key]))
			}
		}

		return strings.Join(parts, ", ")
	case map[string]any:
		parts := make([]string, 0, len(v))
		for _, key := range []string{"command", "tool", "path", "cwd", "target", "reason"} {
			if part := metadataValueSummary(v[key]); part != "" {
				parts = append(parts, key+"="+part)
			}
		}

		return strings.Join(parts, ", ")
	default:
		return safeDisplay(fmt.Sprint(v))
	}
}

func safeDisplay(value string) string {
	return strings.TrimSpace(stripUnsafeTerminalChars(value))
}

func stripUnsafeTerminalChars(value string) string {
	var b strings.Builder

	for i := 0; i < len(value); {
		r, size := utf8.DecodeRuneInString(value[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}

		if r == '\x1b' {
			i = skipEscapeSequence(value, i+size)
			continue
		}

		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')

			i += size

			continue
		}

		if unicode.IsControl(r) {
			i += size
			continue
		}

		b.WriteRune(r)

		i += size
	}

	return strings.Join(strings.Fields(b.String()), " ")
}

func skipEscapeSequence(value string, start int) int {
	if start >= len(value) {
		return start
	}

	switch value[start] {
	case '[':
		for i := start + 1; i < len(value); i++ {
			if value[i] >= 0x40 && value[i] <= 0x7e {
				return i + 1
			}
		}

		return len(value)
	case ']':
		for i := start + 1; i < len(value); i++ {
			if value[i] == '\a' {
				return i + 1
			}

			if value[i] == '\x1b' && i+1 < len(value) && value[i+1] == '\\' {
				return i + 2
			}
		}

		return len(value)
	default:
		_, size := utf8.DecodeRuneInString(value[start:])
		return start + size
	}
}

func truncateStyled(value string, maxWidth int) string {
	return ansi.Truncate(value, maxWidth, "")
}

func truncate(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}

	return string(runes[:maxRunes]) + "..."
}

func nonEmpty(value, fallback string) string {
	if value != "" {
		return value
	}

	return fallback
}

func (g *TUIGuardian) setProfile(profile string) {
	if profile == "" {
		return
	}

	g.mu.Lock()
	g.status.profile = safeDisplay(profile)
	g.mu.Unlock()
}

func (g *TUIGuardian) setSandbox(sandbox string) {
	if sandbox == "" {
		return
	}

	g.mu.Lock()
	g.status.sandbox = safeDisplay(sandbox)
	g.mu.Unlock()
}

func (g *TUIGuardian) currentPanelCursor() int {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return g.panelCursor
}

func (g *TUIGuardian) setPanelCursor(cursor int) {
	g.mu.Lock()
	g.panelCursor = cursor
	g.mu.Unlock()
}

func (g *TUIGuardian) setGrants(grants []sdk.GuardianGrant) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.grants = append([]sdk.GuardianGrant(nil), grants...)
}

func (g *TUIGuardian) setOverlays(overlays []sdk.GuardianPolicyOverlay) {
	safeOverlays := make([]sdk.GuardianPolicyOverlay, 0, len(overlays))
	for _, overlay := range overlays {
		safeOverlays = append(safeOverlays, sanitizedOverlay(overlay))
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.overlays = safeOverlays
}

func sanitizedOverlay(overlay sdk.GuardianPolicyOverlay) sdk.GuardianPolicyOverlay {
	overlay.ID = safeDisplay(overlay.ID)
	overlay.Description = safeDisplay(overlay.Description)
	overlay.Source = safeDisplay(overlay.Source)

	return overlay
}

func (g *TUIGuardian) setProfiles(profiles map[string]sdk.GuardianProfile) {
	g.mu.Lock()
	defer g.mu.Unlock()

	names := make([]string, 0, len(profiles)+1)
	seen := make(map[string]bool, len(profiles)+1)

	for name := range profiles {
		safeName := safeDisplay(name)
		if safeName != "" && !seen[safeName] {
			names = append(names, safeName)
			seen[safeName] = true
		}
	}

	current := safeDisplay(g.status.profile)
	if current != "" && !seen[current] {
		names = append(names, current)
	}

	sort.Strings(names)
	g.profiles = names
}

func (g *TUIGuardian) knownProfilesLocked() []string {
	defaults := defaultGuardianProfiles()
	profiles := make([]string, 0, len(defaults)+len(g.profiles)+1)
	seen := make(map[string]bool, len(g.profiles)+1)

	for _, profile := range defaults {
		profiles = append(profiles, profile)
		seen[profile] = true
	}

	for _, profile := range g.profiles {
		profile = safeDisplay(profile)
		if profile != "" && !seen[profile] {
			profiles = append(profiles, profile)
			seen[profile] = true
		}
	}

	current := safeDisplay(g.status.profile)
	if current != "" && !seen[current] {
		profiles = append(profiles, current)
	}

	sortCustomProfiles(profiles)

	return profiles
}

func defaultGuardianProfiles() []string {
	return []string{defaultGuardianProfile, autoGuardianProfile, yoloGuardianProfile}
}

func sortCustomProfiles(profiles []string) {
	if len(profiles) > 3 {
		sort.Strings(profiles[3:])
	}
}

func (g *TUIGuardian) addDecision(decision sdk.GuardianDecision) {
	if decision.ID == "" {
		return
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.decisions = append([]sdk.GuardianDecision{decision}, g.decisions...)
	if len(g.decisions) > maxRecentDecisions {
		g.decisions = g.decisions[:maxRecentDecisions]
	}
}

func (g *TUIGuardian) currentProfile() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return g.status.profile
}

func (g *TUIGuardian) currentSandbox() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return g.status.sandbox
}

func (g *TUIGuardian) statusText() string {
	g.mu.RLock()
	profile := safeDisplay(g.status.profile)
	sandbox := safeDisplay(g.status.sandbox)
	overlays := append([]sdk.GuardianPolicyOverlay(nil), g.overlays...)
	api := g.api
	g.mu.RUnlock()

	theme := sdk.ThemeInfo{}
	if api != nil {
		theme = api.Theme()
	}

	return statusLabel("Guardian:", theme) + warningStatusValue(profile, profile == yoloGuardianProfile, theme) +
		statusOverlayText(overlays) +
		statusLabel(" | Sandbox:", theme) + warningStatusValue(sandbox, sandbox == defaultSandboxState, theme)
}

func statusOverlayText(overlays []sdk.GuardianPolicyOverlay) string {
	labels := overlayLabels(overlays)
	if len(labels) == 0 {
		return ""
	}

	return " + " + strings.Join(labels, " + ")
}

func overlayLabels(overlays []sdk.GuardianPolicyOverlay) []string {
	labels := make([]string, 0, len(overlays))
	for _, overlay := range overlays {
		label := overlayStatusLabel(overlay)
		if label != "" {
			labels = append(labels, label)
		}
	}

	return labels
}

func overlayStatusLabel(overlay sdk.GuardianPolicyOverlay) string {
	for _, value := range []string{overlay.ID, overlay.Description, overlay.Source} {
		if label := safeDisplay(value); label != "" {
			return label
		}
	}

	return ""
}

func statusLabel(value string, theme sdk.ThemeInfo) string {
	if theme.Muted == "" {
		return value
	}

	return lipgloss.NewStyle().Foreground(lipgloss.Color(theme.Muted)).Render(value)
}

func warningStatusValue(value string, warning bool, theme sdk.ThemeInfo) string {
	if !warning {
		return value
	}

	return lipgloss.NewStyle().Foreground(lipgloss.Color(statusWarningColor(theme))).Render(value)
}

func statusWarningColor(theme sdk.ThemeInfo) string {
	return theme.Warning
}

func (g *TUIGuardian) summaryText() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	overlaySummary := "none"
	if labels := overlayLabels(g.overlays); len(labels) > 0 {
		overlaySummary = strings.Join(labels, ", ")
	}

	return fmt.Sprintf(
		"Guardian %s; sandbox %s; overlays %s; %d session grant(s)",
		safeDisplay(g.status.profile),
		safeDisplay(g.status.sandbox),
		overlaySummary,
		len(g.grants),
	)
}

func (g *TUIGuardian) grantsText() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if len(g.grants) == 0 {
		return "Guardian grants: none"
	}

	parts := make([]string, 0, len(g.grants))
	for _, grant := range g.grants {
		label := safeDisplay(grant.ID)
		if label == "" {
			label = safeDisplay(string(grant.Scope))
		}

		if target := guardianApprovalTarget(grant.Request); target != "" {
			label += " " + target
		}

		parts = append(parts, label)
	}

	return "Guardian grants: " + strings.Join(parts, "; ")
}

func (g *TUIGuardian) clearGrantsFromPanel() {
	g.mu.RLock()
	bus := g.bus
	g.mu.RUnlock()

	if bus != nil {
		bus.Publish(sdk.NewEvent(sdk.GuardianClearGrantsTopic, sdk.GuardianClearGrantsRequest{}))
	}

	g.setGrants(nil)
	g.refreshPanel()
}

func (g *TUIGuardian) selectProfile(profile string) {
	g.mu.RLock()
	current := g.status.profile
	bus := g.bus
	g.mu.RUnlock()

	next := safeDisplay(profile)
	if next == "" || next == current {
		return
	}

	g.setProfile(next)

	if bus != nil {
		bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
			PreviousProfile: current,
			CurrentProfile:  next,
		}))
	}

	g.refreshPanel()
}

func (g *TUIGuardian) cycleProfile() {
	g.mu.RLock()
	current := g.status.profile
	profiles := g.knownProfilesLocked()
	bus := g.bus
	g.mu.RUnlock()

	if bus == nil {
		return
	}

	current = safeDisplay(current)

	currentIndex := slices.Index(profiles, current)
	if currentIndex < 0 {
		currentIndex = -1
	}

	next := profiles[(currentIndex+1)%len(profiles)]
	if next == "" || next == current {
		return
	}

	g.setProfile(next)

	bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
		PreviousProfile: current,
		CurrentProfile:  next,
	}))

	g.refreshPanel()
}

func (g *TUIGuardian) hidePanel() {
	g.mu.RLock()
	api := g.api
	g.mu.RUnlock()

	if api != nil {
		api.HidePanel(guardianPanelID)
		api.RequestRedraw()
	}
}

func isShiftTabEvent(ev tui.KeyEvent) bool {
	return ev.String == guardianProfileCycleKeybind || (ev.Code == '\t' && tea.KeyMod(ev.Mod).Contains(tea.ModShift))
}

func grantLabel(grant sdk.GuardianGrant) string {
	label := nonEmpty(safeDisplay(grant.ID), safeDisplay(string(grant.Scope)))
	if target := guardianApprovalTarget(grant.Request); target != "" {
		label += " " + target
	}

	return label
}

func decisionLabel(decision sdk.GuardianDecision) string {
	parts := []string{safeDisplay(string(decision.Action))}
	if decision.Profile != "" {
		parts = append(parts, "profile="+safeDisplay(decision.Profile))
	}

	if decision.Reason != "" {
		parts = append(parts, truncate(safeDisplay(decision.Reason), 80))
	}

	if decision.RequestID != "" {
		parts = append(parts, "request="+safeDisplay(decision.RequestID))
	}

	return strings.Join(parts, " ")
}

func profileChangeNotification(previous, current string) string {
	if previous != "" && previous != current {
		return "Guardian profile changed: " + safeDisplay(previous) + " -> " + safeDisplay(current)
	}

	return "Guardian profile: " + safeDisplay(current)
}

func decisionNotification(decision sdk.GuardianDecision) (string, sdk.NotifyLevel, bool) {
	if decision.Action != sdk.GuardianDecisionBlock {
		return "", sdk.NotifyInfo, false
	}

	message := "Guardian blocked: " + decisionNotificationTarget(decision)
	if decision.Reason != "" {
		message += " - " + truncate(safeDisplay(decision.Reason), 120)
	}

	if isRepeatedDenial(decision) {
		message = "Guardian repeated denial: " + decisionNotificationTarget(decision)
		if decision.Reason != "" {
			message += " - " + truncate(safeDisplay(decision.Reason), 120)
		}
	}

	return message, sdk.NotifyWarning, true
}

func decisionNotificationTarget(decision sdk.GuardianDecision) string {
	if target := metadataString(decision.Metadata, "target", "command", "tool", "path"); target != "" {
		return truncate(target, 80)
	}

	if decision.RequestID != "" {
		return "request " + safeDisplay(decision.RequestID)
	}

	if decision.ID != "" {
		return "decision " + safeDisplay(decision.ID)
	}

	return "request"
}

func isRepeatedDenial(decision sdk.GuardianDecision) bool {
	if repeated, ok := decision.Metadata["repeated_denial"].(bool); ok && repeated {
		return true
	}

	denialCount, ok := decision.Metadata["denial_count"].(int)

	return ok && denialCount > 1
}

func expansionResolutionNotification(resolution sdk.SandboxExpansionResolution) (string, sdk.NotifyLevel, bool) {
	requestID := metadataString(resolution.Metadata, "request_id")
	target := nonEmpty(safeDisplay(requestID), "request")
	scope := metadataString(resolution.Metadata, "scope")

	switch resolution.State {
	case sdk.SandboxExpansionAllowed:
		message := "Sandbox expansion allowed: " + target
		if scope != "" {
			message += " (" + scope + ")"
		}

		return message, sdk.NotifySuccess, true
	case sdk.SandboxExpansionDenied:
		message := "Sandbox expansion denied: " + target
		if resolution.Reason != "" {
			message += " - " + truncate(safeDisplay(resolution.Reason), 120)
		}

		return message, sdk.NotifyWarning, true
	default:
		return "", sdk.NotifyInfo, false
	}
}

func sandboxStatusLabel(status sdk.SandboxStatus) string {
	switch status.Availability {
	case sdk.SandboxAvailabilityAvailable:
		return "on"
	case sdk.SandboxAvailabilityDegraded:
		return "degraded"
	case sdk.SandboxAvailabilityUnavailable:
		return "off"
	default:
		return defaultSandboxState
	}
}
