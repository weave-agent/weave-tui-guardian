package tuiguardian

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tui "github.com/weave-agent/weave-tui"
	"github.com/weave-agent/weave/sdk"
)

type mockUI struct {
	mu        sync.Mutex
	statuses  map[string]string
	commands  map[string]func(string) error
	renderers map[string]sdk.ToolRenderer
	bindings  []sdk.Keybinding
	notices   []mockNotice

	selectTitle    string
	selectItems    []string
	selectIndex    int
	selectErr      error
	selectCalls    int
	selectTitles   []string
	selectItemSets [][]string
	selectIndexes  []int
	selectErrs     []error
}

type mockNotice struct {
	message string
	level   sdk.NotifyLevel
}

type mockConfig struct {
	extensionConfigs map[string]map[string]any
	err              error
}

func (m mockConfig) FilePath() string { return "" }

func (m mockConfig) ProjectDir() string { return "" }

func (m mockConfig) IsHeadless() bool { return true }

func (m mockConfig) RespectGitignore() bool { return true }

func (m mockConfig) ExtensionConfig(scope, name string, target any) error {
	if m.err != nil {
		return m.err
	}

	sandboxCfg, ok := target.(*sandboxExtensionConfig)
	if !ok || scope != "sandbox" || name != "" {
		return nil
	}

	if values := m.extensionConfigs[scope]; values != nil {
		if value, ok := values["allow_unsandboxed_fallback"].(bool); ok {
			sandboxCfg.AllowUnsandboxedFallback = &value
		}
	}

	return nil
}

type mockTUIAPI struct {
	mu            sync.Mutex
	panels        map[string]mockPanel
	redraws       int
	order         []string
	inputHandlers []func(tui.KeyEvent)
	theme         sdk.ThemeInfo
}

type mockPanel struct {
	config tui.PanelConfig
	drawer tui.PanelDrawer
}

func newMockTUIAPI() *mockTUIAPI {
	return &mockTUIAPI{panels: make(map[string]mockPanel)}
}

func (m *mockTUIAPI) ShowPanel(config tui.PanelConfig, drawer tui.PanelDrawer) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.panels[config.ID] = mockPanel{config: config, drawer: drawer}
}

func (m *mockTUIAPI) HidePanel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.panels, id)
}

func (m *mockTUIAPI) RemovePanel(id string) {
	m.HidePanel(id)
}

func (m *mockTUIAPI) PanelVisible(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	_, ok := m.panels[id]

	return ok
}

func (m *mockTUIAPI) PanelTray() tui.PanelTrayAPI { return m }

func (m *mockTUIAPI) SetOrder(ids []string) { m.order = append([]string(nil), ids...) }

func (m *mockTUIAPI) GetOrder() []string { return append([]string(nil), m.order...) }

func (m *mockTUIAPI) Theme() sdk.ThemeInfo { return m.theme }

func (m *mockTUIAPI) Size() (int, int) { return 80, 24 }

func (m *mockTUIAPI) EditorText() string { return "" }

func (m *mockTUIAPI) SetEditorText(string) {}

func (m *mockTUIAPI) PasteToEditor(string) {}

func (m *mockTUIAPI) RegisterRichRenderer(string, tui.RichToolRenderer) {}

func (m *mockTUIAPI) RegisterMessageRenderer(string, sdk.MessageRenderer) {}

func (m *mockTUIAPI) SetFooter(tui.TUIComponent) {}

func (m *mockTUIAPI) SetHeader(tui.TUIComponent) {}

func (m *mockTUIAPI) OnTerminalInput(handler func(tui.KeyEvent)) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.inputHandlers = append(m.inputHandlers, handler)
}

func (m *mockTUIAPI) AddAutocomplete(tui.AutocompleteProvider) {}

func (m *mockTUIAPI) SetWorkingFrames([]string, time.Duration) {}

func (m *mockTUIAPI) RegisterTheme(string, tui.ThemeDef) error { return nil }

func (m *mockTUIAPI) RequestRedraw() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.redraws++
}

func (m *mockTUIAPI) sendKey(ev tui.KeyEvent) {
	m.mu.Lock()
	handlers := append([]func(tui.KeyEvent){}, m.inputHandlers...)
	m.mu.Unlock()

	for _, handler := range handlers {
		handler(ev)
	}
}

func newMockUI() *mockUI {
	return &mockUI{
		statuses:    make(map[string]string),
		commands:    make(map[string]func(string) error),
		renderers:   make(map[string]sdk.ToolRenderer),
		selectIndex: -1,
	}
}

func (m *mockUI) Select(title string, items []string, _ ...sdk.SelectOption) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	call := m.selectCalls
	m.selectTitle = title

	m.selectItems = append([]string(nil), items...)
	m.selectTitles = append(m.selectTitles, title)
	m.selectItemSets = append(m.selectItemSets, append([]string(nil), items...))
	m.selectCalls++

	idx := m.selectIndex
	if call < len(m.selectIndexes) {
		idx = m.selectIndexes[call]
	}

	err := m.selectErr
	if call < len(m.selectErrs) {
		err = m.selectErrs[call]
	}

	return idx, err
}

func (m *mockUI) Confirm(string, ...sdk.ConfirmOption) (bool, error) {
	return false, nil
}

func (m *mockUI) Input(string, ...sdk.InputOption) (string, error) {
	return "", nil
}

func (m *mockUI) MultiSelect(string, []string, []bool, ...sdk.SelectOption) ([]int, error) {
	return nil, nil
}

func (m *mockUI) Editor(string, string, ...sdk.EditorOption) (string, error) {
	return "", nil
}

func (m *mockUI) SetStatus(key, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.statuses[key] = text
}

func (m *mockUI) Notify(message string) {
	m.NotifyTyped(message, sdk.NotifyInfo)
}

func (m *mockUI) NotifyTyped(message string, level sdk.NotifyLevel) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.notices = append(m.notices, mockNotice{message: message, level: level})
}

func (m *mockUI) ShowError(string) {}

func (m *mockUI) SetWorking(string) {}

func (m *mockUI) ClearWorking() {}

func (m *mockUI) RegisterCommand(name string, handler func(string) error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.commands[name] = handler
}

func (m *mockUI) RegisterRenderer(toolName string, renderer sdk.ToolRenderer) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.renderers[toolName] = renderer
}

func (m *mockUI) RegisterKeybinding(kb sdk.Keybinding) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.bindings = append(m.bindings, kb)
}

func (m *mockUI) SetTheme(string) error {
	return nil
}

func (m *mockUI) ListThemes() []string {
	return nil
}

type mockGuardian struct {
	snapshot     sdk.GuardianSnapshot
	err          error
	snapshotFunc func(context.Context) (sdk.GuardianSnapshot, error)
}

func (m *mockGuardian) Decide(context.Context, sdk.GuardianRequest) (sdk.GuardianDecision, error) {
	return sdk.GuardianDecision{}, nil
}

func (m *mockGuardian) Resolve(context.Context, string, sdk.GuardianResolution) error {
	return nil
}

func (m *mockGuardian) Snapshot(ctx context.Context) (sdk.GuardianSnapshot, error) {
	if m.snapshotFunc != nil {
		return m.snapshotFunc(ctx)
	}

	if m.err != nil {
		return sdk.GuardianSnapshot{}, m.err
	}

	return m.snapshot, nil
}

type mockSandboxer struct {
	status sdk.SandboxStatus
	err    error
}

func (m *mockSandboxer) WrapCommand(context.Context, sdk.SandboxCommandRequest) (sdk.SandboxCommand, error) {
	return sdk.SandboxCommand{}, nil
}

func (m *mockSandboxer) Status(context.Context) (sdk.SandboxStatus, error) {
	if m.err != nil {
		return sdk.SandboxStatus{}, m.err
	}

	return m.status, nil
}

func (m *mockSandboxer) RequestExpansion(context.Context, sdk.SandboxExpansionRequest) (sdk.SandboxExpansion, error) {
	return sdk.SandboxExpansion{}, nil
}

func (m *mockSandboxer) ResolveExpansion(context.Context, string, sdk.SandboxExpansionResolution) error {
	return nil
}

type mockBus struct {
	mu            sync.Mutex
	handlers      map[string][]sdk.Handler
	events        []sdk.Event
	handlerErrors []error
}

func newMockBus() *mockBus {
	return &mockBus{handlers: make(map[string][]sdk.Handler)}
}

func (m *mockBus) Publish(ev sdk.Event) {
	m.mu.Lock()
	m.events = append(m.events, ev)
	handlers := append([]sdk.Handler(nil), m.handlers[ev.Topic]...)
	m.mu.Unlock()

	for _, handler := range handlers {
		if err := handler(ev); err != nil {
			m.mu.Lock()
			m.handlerErrors = append(m.handlerErrors, err)
			m.mu.Unlock()
		}
	}
}

func (m *mockBus) On(topic string, handler sdk.Handler) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.handlers[topic] = append(m.handlers[topic], handler)
}

func (m *mockBus) OnAll(sdk.Handler) {}

func (m *mockBus) Off(sdk.Handler) {}

func (m *mockBus) Close() error {
	return nil
}

func (m *mockBus) publishedPayloads(topic string) []any {
	m.mu.Lock()
	defer m.mu.Unlock()

	payloads := make([]any, 0)

	for _, ev := range m.events {
		if ev.Topic == topic {
			payloads = append(payloads, ev.Payload)
		}
	}

	return payloads
}

func (m *mockBus) handlerTopics() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	topics := make([]string, 0, len(m.handlers))
	for topic := range m.handlers {
		topics = append(topics, topic)
	}

	return topics
}

func (m *mockBus) errors() []error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]error(nil), m.handlerErrors...)
}

func (m *mockUI) status() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return plainStatus(m.statuses[statusKey])
}

func plainStatus(status string) string {
	return stripUnsafeTerminalChars(status)
}

func (m *mockUI) command() func(string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.commands[guardianCommand]
}

func (m *mockUI) notifications() []mockNotice {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]mockNotice(nil), m.notices...)
}

func (m *mockUI) keybindings() []sdk.Keybinding {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]sdk.Keybinding(nil), m.bindings...)
}

func (m *mockUI) selectedTitle() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.selectTitle
}

func (m *mockUI) selectedItems() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.selectItems...)
}

func (m *mockUI) selectedTitleAt(index int) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if index < 0 || index >= len(m.selectTitles) {
		return ""
	}

	return m.selectTitles[index]
}

func (m *mockUI) selectedItemsAt(index int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if index < 0 || index >= len(m.selectItemSets) {
		return nil
	}

	return append([]string(nil), m.selectItemSets[index]...)
}

func (m *mockUI) selectedCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.selectCalls
}

func (m *mockTUIAPI) panel() (mockPanel, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	panel, ok := m.panels[guardianPanelID]

	return panel, ok
}

func renderedPanel(t *testing.T, drawer tui.PanelDrawer, width, height int) string {
	t.Helper()

	screen := uv.NewScreenBuffer(width, height)
	drawer.Draw(screen, uv.Rect(0, 0, width, height))

	return screen.Render()
}

func (m *mockTUIAPI) redrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.redraws
}

func TestUIExtensionRegistered(t *testing.T) {
	assert.Contains(t, sdk.ListUIExtensions(), extensionName)

	extensions := sdk.GetUIExtensions(sdk.NoopConfig{})
	require.NotEmpty(t, extensions)

	var found bool

	for _, extension := range extensions {
		if extension.Name() == extensionName {
			found = true

			assert.IsType(t, &TUIGuardian{}, extension)
		}
	}

	assert.True(t, found)
}

func TestTUIGuardianName(t *testing.T) {
	assert.Equal(t, extensionName, New().Name())
}

func TestNewGuardianFromConfigHonorsUnsandboxedFallback(t *testing.T) {
	guardian, err := newGuardianFromConfig(mockConfig{extensionConfigs: map[string]map[string]any{
		"sandbox": {
			"allow_unsandboxed_fallback": false,
		},
	}})

	require.NoError(t, err)
	assert.False(t, guardian.unsandboxedExpansionAllowed())
}

func TestNewGuardianFromConfigEnablesUnsandboxedFallbackByDefault(t *testing.T) {
	guardian, err := newGuardianFromConfig(mockConfig{})

	require.NoError(t, err)
	assert.True(t, guardian.unsandboxedExpansionAllowed())
}

func TestTUIGuardianRegisterSetsInitialStatus(t *testing.T) {
	ui := newMockUI()

	New().Register(ui)

	assert.Equal(t, "Guardian:ask | Sandbox:off", plainStatus(ui.statuses[statusKey]))
}

func TestStatusTextColorsYoloAndSandboxOffWithThemeWarning(t *testing.T) {
	guardian := New()
	guardian.setProfile("yolo")

	api := newMockTUIAPI()
	api.theme = sdk.ThemeInfo{Muted: "240", Warning: "220"}
	guardian.RegisterTUI(api)

	status := guardian.statusText()

	assert.Contains(t, status, "\x1b[38;5;220m")
	assert.Contains(t, status, "\x1b[38;5;240m | Sandbox:\x1b[m")
	assert.Equal(t, "Guardian:yolo | Sandbox:off", plainStatus(status))
}

func TestStatusTextOmitsOverlaysWhenNoneActive(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")

	assert.Equal(t, "Guardian:auto | Sandbox:off", plainStatus(guardian.statusText()))
}

func TestStatusTextIncludesOneActiveOverlay(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")
	guardian.setOverlays([]sdk.GuardianPolicyOverlay{
		{ID: "plan-mode", Description: "temporary planning policy", Source: "planner"},
	})

	assert.Equal(t, "Guardian:auto + plan-mode | Sandbox:off", plainStatus(guardian.statusText()))
}

func TestStatusTextIncludesMultipleActiveOverlays(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")
	guardian.setOverlays([]sdk.GuardianPolicyOverlay{
		{ID: "plan-mode"},
		{ID: "safety-review"},
	})

	assert.Equal(t, "Guardian:auto + plan-mode + safety-review | Sandbox:off", plainStatus(guardian.statusText()))
}

func TestStatusTextUsesSanitizedOverlayLabels(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")
	guardian.setOverlays([]sdk.GuardianPolicyOverlay{
		{ID: " plan\x1b[31m-mode\n"},
		{Description: "\ttemporary\r\npolicy"},
		{Source: "source\x00only"},
	})

	assert.Equal(t, "Guardian:auto + plan-mode + temporary policy + sourceonly | Sandbox:off", plainStatus(guardian.statusText()))
}

func TestTUIGuardianRegisterAddsGuardianKeybinding(t *testing.T) {
	ui := newMockUI()

	New().Register(ui)

	require.Len(t, ui.keybindings(), 1)
	assert.Equal(t, guardianProfileCycleKey, ui.keybindings()[0].Name)
	assert.Equal(t, []string{guardianProfileCycleKeybind}, ui.keybindings()[0].Keys)
	assert.Equal(t, "Cycle Guardian profile", ui.keybindings()[0].Description)
}

func TestTUIGuardianDoesNotRegisterLegacySandboxCycleBehavior(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	const (
		legacySandboxCycleTopic      = "sandbox.cycle"
		legacySandboxModeChangeTopic = "sandbox.mode.change"
	)

	guardian.Register(ui)
	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)

	require.Len(t, ui.keybindings(), 1)
	assert.Equal(t, guardianProfileCycleKey, ui.keybindings()[0].Name)
	assert.NotContains(t, bus.handlerTopics(), legacySandboxCycleTopic)
	assert.NotContains(t, bus.handlerTopics(), legacySandboxModeChangeTopic)

	api.sendKey(tui.KeyEvent{String: guardianProfileCycleKeybind})

	assert.Len(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic), 1)
	assert.Empty(t, bus.publishedPayloads(legacySandboxCycleTopic))
	assert.Empty(t, bus.publishedPayloads(legacySandboxModeChangeTopic))
}

func TestTUIGuardianRegisterTUIShowsPanelOnOpenEventAndRequestsSnapshot(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	panel, ok := api.panel()
	require.True(t, ok)
	assert.Equal(t, "Guardian", panel.config.Title)
	assert.Equal(t, tui.AsOverlay, panel.config.Placement)
	assert.True(t, panel.config.Blocking)
	assert.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 1)
	assert.Equal(t, 1, api.redrawCount())
}

func TestTUIGuardianRegisterTUIDoesNotOpenPanelOnCtrlS(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)

	api.sendKey(tui.KeyEvent{String: "ctrl+s"})

	_, ok := api.panel()
	assert.False(t, ok)
	assert.Empty(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic))
}

func TestTUIGuardianRegisterTUICyclesProfileOnShiftTab(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)

	api.sendKey(tui.KeyEvent{String: guardianProfileCycleKeybind})

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "ask", change.PreviousProfile)
	assert.Equal(t, "auto", change.CurrentProfile)
	assert.Equal(t, "Guardian:auto | Sandbox:off", ui.status())
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian profile changed: ask -> auto", ui.notifications()[0].message)
}

func TestTUIGuardianRegisterTUIIgnoresShiftTabBeforeBusRegistration(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterTUI(api)

	api.sendKey(tui.KeyEvent{String: guardianProfileCycleKeybind})

	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
	assert.Equal(t, "ask", guardian.currentProfile())
}

func TestTUIGuardianRegisterTUIIgnoresShiftTabWhenPanelOpen(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	api.sendKey(tui.KeyEvent{String: guardianProfileCycleKeybind})

	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.True(t, api.PanelVisible(guardianPanelID))

	panel, ok := api.panel()
	require.True(t, ok)
	assert.Contains(t, renderedPanel(t, panel.drawer, 60, 14), "Profile: ask")
}

func TestTUIGuardianRegisterTUIDetectsShiftTabModifier(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)

	api.sendKey(tui.KeyEvent{Code: '\t', Mod: int(tea.ModShift), String: "tab"})

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "auto", change.CurrentProfile)
}

func TestTUIGuardianRegisterTUIDoesNotTreatPlainTabAsShiftTab(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)

	api.sendKey(tui.KeyEvent{Code: '\t', String: "tab"})

	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
	assert.Equal(t, "ask", guardian.currentProfile())
}

func TestTUIGuardianRegisterWithBusRequestsSandboxStatus(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()

	New().RegisterWithBus(ui, bus)

	assert.Len(t, bus.publishedPayloads(sdk.SandboxStatusRequestTopic), 1)
}

func TestTUIGuardianRegisterTUIRequestsSandboxStatusAfterBusRegistration(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	guardian.RegisterTUI(api)

	assert.Len(t, bus.publishedPayloads(sdk.SandboxStatusRequestTopic), 2)
}

func TestTUIGuardianRegisterWithBusUpdatesInitialGuardianAndSandboxStatus(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, &mockGuardian{
		snapshot: sdk.GuardianSnapshot{CurrentProfile: "auto"},
	}))
	assert.Equal(t, "Guardian:auto | Sandbox:off", ui.status())

	bus.Publish(sdk.NewEvent(sdk.SandboxRegisteredTopic, &mockSandboxer{
		status: sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityAvailable},
	}))
	assert.Equal(t, "Guardian:auto | Sandbox:on", ui.status())
}

func TestTUIGuardianRegisterWithBusStoresInitialGuardianOverlays(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	api := newMockTUIAPI()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	guardian.RegisterTUI(api)
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))
	require.True(t, api.PanelVisible(guardianPanelID))

	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, &mockGuardian{
		snapshot: sdk.GuardianSnapshot{
			CurrentProfile: "auto",
			Overlays: []sdk.GuardianPolicyOverlay{
				{
					ID:          "plan-mode",
					Source:      "planner",
					Description: "temporary planning policy",
				},
			},
		},
	}))

	assert.Equal(t, "Guardian:auto + plan-mode | Sandbox:off", ui.status())
	assert.Equal(t, []sdk.GuardianPolicyOverlay{
		{
			ID:          "plan-mode",
			Source:      "planner",
			Description: "temporary planning policy",
		},
	}, guardianOverlays(t, guardian))

	panel, ok := api.panel()
	require.True(t, ok)
	assert.Contains(t, renderedPanel(t, panel.drawer, 80, 24), "plan-mode - temporary planning policy (source: planner)")
	assert.GreaterOrEqual(t, api.redrawCount(), 2)
}

func TestTUIGuardianRegisterWithBusReportsInitialGuardianSnapshotError(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, &mockGuardian{
		err: errors.New("snapshot failed"),
	}))

	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
	require.Len(t, bus.errors(), 1)
	assert.Contains(t, bus.errors()[0].Error(), "guardian snapshot: snapshot failed")
}

func TestTUIGuardianRegisterWithBusTimesOutInitialGuardianSnapshot(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, &mockGuardian{
		snapshotFunc: func(ctx context.Context) (sdk.GuardianSnapshot, error) {
			<-ctx.Done()
			return sdk.GuardianSnapshot{}, ctx.Err()
		},
	}))

	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
	require.Len(t, bus.errors(), 1)
	assert.Contains(t, bus.errors()[0].Error(), "guardian snapshot: context deadline exceeded")
}

func TestTUIGuardianRegisterWithBusReportsInitialSandboxStatusError(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxRegisteredTopic, &mockSandboxer{
		err: errors.New("status failed"),
	}))

	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
	require.Len(t, bus.errors(), 1)
	assert.Contains(t, bus.errors()[0].Error(), "sandbox status: status failed")
}

func TestTUIGuardianRegisterWithBusRegistersGuardianCommand(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()

	New().RegisterWithBus(ui, bus)

	require.NotNil(t, ui.command())
}

func TestGuardianCommandOpensPanelRequestsSnapshotAndShowsSummary(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "auto",
		Grants: []sdk.GuardianGrant{
			{
				ID:    "grant-1",
				Scope: sdk.GuardianGrantScopeSession,
				Request: sdk.GuardianRequest{
					ID:      "request-1",
					Command: "go test ./...",
				},
			},
		},
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
			{Description: "temporary policy"},
		},
	}))

	require.NoError(t, ui.command()(""))

	_, ok := api.panel()
	require.True(t, ok)
	assert.Empty(t, bus.publishedPayloads(guardianPanelOpenTopic))
	assert.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 1)
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian auto; sandbox off; overlays plan-mode, temporary policy; 1 session grant(s)", ui.notifications()[0].message)
}

func TestGuardianCommandSummaryShowsNoOverlays(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "auto",
	}))

	require.NoError(t, ui.command()(""))

	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian auto; sandbox off; overlays none; 0 session grant(s)", ui.notifications()[0].message)
}

func TestGuardianProfileCommandPublishesProfileChange(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)

	require.NoError(t, ui.command()("profile yolo"))

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "ask", change.PreviousProfile)
	assert.Equal(t, "yolo", change.CurrentProfile)
	assert.Equal(t, "Guardian:yolo | Sandbox:off", ui.status())
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian profile changed: ask -> yolo", ui.notifications()[0].message)
}

func TestGuardianProfileCommandRejectsUnknownProfile(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	err := ui.command()("profile missing")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown guardian profile: missing")
	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
}

func TestGuardianProfileChangeEventUpdatesStatusAndNotifies(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
		PreviousProfile: "ask",
		CurrentProfile:  "auto",
	}))

	assert.Equal(t, "Guardian:auto | Sandbox:off", ui.status())
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian profile changed: ask -> auto", ui.notifications()[0].message)
	assert.Equal(t, sdk.NotifyInfo, ui.notifications()[0].level)
}

func TestGuardianProfileChangeEventAcceptsUnknownCustomProfile(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
		PreviousProfile: "ask",
		CurrentProfile:  "team",
	}))

	assert.Equal(t, "Guardian:team | Sandbox:off", ui.status())
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian profile changed: ask -> team", ui.notifications()[0].message)

	require.NoError(t, ui.command()("profile team"))
	assert.Equal(t, "Guardian:team | Sandbox:off", ui.status())
}

func TestGuardianProfileCommandAcceptsSnapshotProfile(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Profiles: map[string]sdk.GuardianProfile{
			"team": {Name: "team"},
		},
	}))

	require.NoError(t, ui.command()("profile team"))

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "team", change.CurrentProfile)
}

func TestGuardianProfileCommandRejectsOverlayOnlyID(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))

	err := ui.command()("profile plan-mode")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown guardian profile: plan-mode")
	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.Equal(t, "Guardian:ask + plan-mode | Sandbox:off", ui.status())
}

func TestGuardianProfileCommandAcceptsOverlayIDWhenAlsoRealProfile(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Profiles: map[string]sdk.GuardianProfile{
			"plan-mode": {Name: "plan-mode"},
		},
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))

	require.NoError(t, ui.command()("profile plan-mode"))

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "plan-mode", change.CurrentProfile)
}

func TestTUIGuardianSnapshotStoresSanitizedOverlays(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Overlays: []sdk.GuardianPolicyOverlay{
			{
				ID:          " plan\x1b[31m-mode\n",
				Source:      "\tplanner\x00",
				Description: "temporary\r\npolicy",
			},
		},
	}))

	assert.Equal(t, []sdk.GuardianPolicyOverlay{
		{
			ID:          "plan-mode",
			Source:      "planner",
			Description: "temporary policy",
		},
	}, guardianOverlays(t, guardian))
}

func TestTUIGuardianEmptySnapshotClearsOverlays(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))
	require.Len(t, guardianOverlays(t, guardian), 1)

	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
	}))

	assert.Empty(t, guardianOverlays(t, guardian))
}

func TestTUIGuardianIgnoresInvalidGuardianSnapshotPayload(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "auto",
		Profiles: map[string]sdk.GuardianProfile{
			"auto": {Name: "auto"},
		},
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))

	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, "snapshot"))

	assert.Equal(t, "Guardian:auto + plan-mode | Sandbox:off", ui.status())
	assert.Equal(t, []sdk.GuardianPolicyOverlay{{ID: "plan-mode"}}, guardianOverlays(t, guardian))
	assert.Empty(t, bus.errors())
}

func TestCycleProfileAdvancesAndWrapsKnownProfiles(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:auto | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:yolo | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 3)
	change, ok := payloads[2].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "yolo", change.PreviousProfile)
	assert.Equal(t, "ask", change.CurrentProfile)
}

func TestCycleProfileUsesUpdatedLocalStateForRapidCycles(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)

	guardian.cycleProfile()
	guardian.cycleProfile()

	assert.Equal(t, "Guardian:yolo | Sandbox:off", ui.status())

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 2)

	first, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "ask", first.PreviousProfile)
	assert.Equal(t, "auto", first.CurrentProfile)

	second, ok := payloads[1].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "auto", second.PreviousProfile)
	assert.Equal(t, "yolo", second.CurrentProfile)
}

func TestCycleProfileIncludesCustomProfilesInOrder(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "yolo",
		Profiles: map[string]sdk.GuardianProfile{
			"zeta": {Name: "zeta"},
			"team": {Name: "team"},
		},
	}))

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:team | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:zeta | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
}

func TestCycleProfileKeepsDefaultsWhenOnlyCustomProfileKnown(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
		PreviousProfile: "ask",
		CurrentProfile:  "team",
	}))

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 2)
	change, ok := payloads[1].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "team", change.PreviousProfile)
	assert.Equal(t, "ask", change.CurrentProfile)
}

func TestCycleProfileAddsCurrentCustomProfileBeforeWrapping(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	guardian.setProfile("local")

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "local", change.PreviousProfile)
	assert.Equal(t, "ask", change.CurrentProfile)
}

func TestCycleProfileRetainsSnapshotCurrentProfileWhenProfilesOmitIt(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "team",
		Profiles: map[string]sdk.GuardianProfile{
			"zeta": {Name: "zeta"},
		},
	}))

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:zeta | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:auto | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:yolo | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:team | Sandbox:off", ui.status())
}

func TestCycleProfileSkipsOverlayIDs(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "yolo",
		Profiles: map[string]sdk.GuardianProfile{
			"team": {Name: "team"},
		},
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:team + plan-mode | Sandbox:off", ui.status())

	guardian.cycleProfile()
	assert.Equal(t, "Guardian:ask + plan-mode | Sandbox:off", ui.status())

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 2)

	for _, payload := range payloads {
		change, ok := payload.(sdk.GuardianProfileChange)
		require.True(t, ok)
		assert.NotEqual(t, "plan-mode", change.CurrentProfile)
	}
}

func TestSandboxStatusEventUpdatesCompactStatus(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.Register(ui)
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxStatusTopic, sdk.SandboxStatus{
		Availability: sdk.SandboxAvailabilityAvailable,
	}))

	assert.Equal(t, "Guardian:ask | Sandbox:on", ui.status())

	bus.Publish(sdk.NewEvent(sdk.SandboxStatusTopic, sdk.SandboxStatus{
		Availability: sdk.SandboxAvailabilityDegraded,
	}))

	assert.Equal(t, "Guardian:ask | Sandbox:degraded", ui.status())
}

func TestGuardianProfileCommandRequiresName(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	err := ui.command()("profile")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "usage: /guardian profile <name>")
	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
}

func TestGuardianProfileCommandAcceptsSnapshotCurrentProfileWhenProfilesOmitIt(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "team",
	}))
	bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
		PreviousProfile: "team",
		CurrentProfile:  "ask",
	}))

	require.NoError(t, ui.command()("profile team"))

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 2)
	change, ok := payloads[1].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "ask", change.PreviousProfile)
	assert.Equal(t, "team", change.CurrentProfile)
}

func TestGuardianGrantsCommandRequestsSnapshotAndShowsCachedGrants(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Grants: []sdk.GuardianGrant{
			{
				ID:    "grant-1",
				Scope: sdk.GuardianGrantScopeSession,
				Request: sdk.GuardianRequest{
					ID:      "request-1",
					Command: "npm install",
				},
			},
		},
	}))

	require.NoError(t, ui.command()("grants"))

	assert.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 1)
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian grants: grant-1 npm install", ui.notifications()[0].message)
}

func TestGuardianClearGrantsCommandPublishesClearRequest(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)

	require.NoError(t, ui.command()("clear-grants"))

	payloads := bus.publishedPayloads(sdk.GuardianClearGrantsTopic)
	require.Len(t, payloads, 1)
	clearRequest, ok := payloads[0].(sdk.GuardianClearGrantsRequest)
	require.True(t, ok)
	assert.Empty(t, clearRequest.GrantIDs)
	assert.Empty(t, clearRequest.Scope)
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian grants cleared", ui.notifications()[0].message)
}

func TestGuardianPanelStateUpdatesFromSnapshotStatusAndDecisions(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "team",
		Profiles: map[string]sdk.GuardianProfile{
			"team": {Name: "team"},
		},
		Grants: []sdk.GuardianGrant{
			{
				ID:    "grant-1",
				Scope: sdk.GuardianGrantScopeSession,
				Request: sdk.GuardianRequest{
					ID:      "request-1",
					Command: "go test ./...",
				},
			},
		},
	}))
	bus.Publish(sdk.NewEvent(sdk.SandboxStatusTopic, sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityAvailable}))
	bus.Publish(sdk.NewEvent(sdk.GuardianDecisionTopic, sdk.GuardianDecision{
		ID:        "decision-1",
		RequestID: "request-2",
		Action:    sdk.GuardianDecisionBlock,
		Profile:   "team",
		Reason:    "blocked by policy",
	}))

	panel, ok := api.panel()
	require.True(t, ok)

	rendered := renderedPanel(t, panel.drawer, 80, 18)
	assert.Contains(t, rendered, "Profile: team")
	assert.Contains(t, rendered, "Sandbox: on")
	assert.Contains(t, rendered, "  * team")
	assert.Contains(t, rendered, "grant-1 go test ./...")
	assert.Contains(t, rendered, "block profile=team blocked by policy request=request-2")
}

func TestGuardianPanelDrawerBuildItemsFlattensGuardianState(t *testing.T) {
	guardian := New()
	guardian.setProfile("team")
	guardian.setProfiles(map[string]sdk.GuardianProfile{
		"team": {Name: "team"},
	})
	guardian.setOverlays([]sdk.GuardianPolicyOverlay{
		{
			ID:                 "plan-mode",
			Source:             "extension",
			Description:        "temporary planning rules",
			OverrideHardBlocks: true,
		},
	})
	guardian.setGrants([]sdk.GuardianGrant{
		{
			ID:    "grant-1",
			Scope: sdk.GuardianGrantScopeSession,
			Request: sdk.GuardianRequest{
				ID:      "request-1",
				Command: "go test ./...",
			},
		},
	})
	guardian.addDecision(sdk.GuardianDecision{
		ID:        "decision-1",
		RequestID: "request-2",
		Action:    sdk.GuardianDecisionBlock,
		Profile:   "team",
		Reason:    "blocked by policy",
	})
	drawer := &guardianPanelDrawer{guardian: guardian}

	items := drawer.buildItems()

	require.Len(t, items, 7)
	assert.Equal(t, []panelItemKind{
		itemOverlay,
		itemProfile,
		itemProfile,
		itemProfile,
		itemProfile,
		itemGrant,
		itemDecision,
	}, []panelItemKind{
		items[0].kind,
		items[1].kind,
		items[2].kind,
		items[3].kind,
		items[4].kind,
		items[5].kind,
		items[6].kind,
	})
	assert.Equal(t, "plan-mode - temporary planning rules (source: extension) (overrides hard blocks)", items[0].label)
	assert.Equal(t, []string{"ask", "auto", "yolo", "team"}, []string{
		items[1].label,
		items[2].label,
		items[3].label,
		items[4].label,
	})
	assert.Equal(t, "grant-1 go test ./...", items[5].label)
	assert.Equal(t, "block profile=team blocked by policy request=request-2", items[6].label)
	assert.Empty(t, items[0].profile)
	assert.Equal(t, "team", items[4].profile)
	assert.Empty(t, items[5].profile)
	assert.Empty(t, items[6].profile)
}

func TestGuardianPanelDrawerBuildItemsKeepsDefaultProfilesWithCustomOnlyState(t *testing.T) {
	guardian := New()
	guardian.addProfile("team")
	drawer := &guardianPanelDrawer{guardian: guardian}

	items := drawer.buildItems()

	require.Len(t, items, 4)
	assert.Equal(t, []string{"ask", "auto", "yolo", "team"}, []string{
		items[0].label,
		items[1].label,
		items[2].label,
		items[3].label,
	})
}

func TestGuardianPanelDrawerBuildItemsUsesDefaultProfilesWhenEmpty(t *testing.T) {
	drawer := &guardianPanelDrawer{guardian: New()}

	items := drawer.buildItems()

	require.Len(t, items, 3)
	assert.Equal(t, []string{"ask", "auto", "yolo"}, []string{items[0].label, items[1].label, items[2].label})

	for _, item := range items {
		assert.Equal(t, itemProfile, item.kind)
	}
}

func TestGuardianPanelDrawerCursorNavigationWraps(t *testing.T) {
	drawer := &guardianPanelDrawer{guardian: New()}
	drawer.buildItems()

	assert.Equal(t, 0, drawer.panelCursor())

	drawer.moveCursor(1)
	assert.Equal(t, 1, drawer.panelCursor())

	drawer.moveCursor(1)
	assert.Equal(t, 2, drawer.panelCursor())

	drawer.moveCursor(1)
	assert.Equal(t, 0, drawer.panelCursor())

	drawer.moveCursor(-1)
	assert.Equal(t, 2, drawer.panelCursor())
}

func TestGuardianPanelDrawerCursorClampsAfterItemsChange(t *testing.T) {
	guardian := New()
	guardian.setPanelCursor(99)
	drawer := &guardianPanelDrawer{
		guardian:     guardian,
		scrollOffset: 99,
	}

	drawer.buildItems()
	assert.Equal(t, 2, drawer.panelCursor())
	assert.Equal(t, 2, drawer.scrollOffset)

	drawer.clampCursor(0)
	assert.Equal(t, 0, drawer.panelCursor())
	assert.Equal(t, 0, drawer.scrollOffset)
}

func TestGuardianDecisionNotificationsForBlocksAndRepeatedDenials(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianDecisionTopic, sdk.GuardianDecision{
		ID:        "decision-1",
		RequestID: "request-1",
		Action:    sdk.GuardianDecisionBlock,
		Reason:    "blocked by policy",
		Metadata: map[string]any{
			"command": "rm -rf /tmp/build",
		},
	}))
	bus.Publish(sdk.NewEvent(sdk.GuardianDecisionTopic, sdk.GuardianDecision{
		ID:        "decision-2",
		RequestID: "request-2",
		Action:    sdk.GuardianDecisionBlock,
		Reason:    "same denied action",
		Metadata: map[string]any{
			"target":       "npm publish",
			"denial_count": 2,
		},
	}))
	bus.Publish(sdk.NewEvent(sdk.GuardianDecisionTopic, sdk.GuardianDecision{
		ID:        "decision-3",
		RequestID: "request-3",
		Action:    sdk.GuardianDecisionAllow,
	}))

	notices := ui.notifications()
	require.Len(t, notices, 2)
	assert.Equal(t, "Guardian blocked: rm -rf /tmp/build - blocked by policy", notices[0].message)
	assert.Equal(t, sdk.NotifyWarning, notices[0].level)
	assert.Equal(t, "Guardian repeated denial: npm publish - same denied action", notices[1].message)
	assert.Equal(t, sdk.NotifyWarning, notices[1].level)
}

func TestSandboxExpansionResolutionNotifications(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionResolutionTopic, sdk.SandboxExpansionResolution{
		State: sdk.SandboxExpansionAllowed,
		Metadata: map[string]any{
			"request_id": "expansion-1",
			"scope":      "session",
		},
	}))
	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionResolutionTopic, sdk.SandboxExpansionResolution{
		State:  sdk.SandboxExpansionDenied,
		Reason: "not allowed by policy",
		Metadata: map[string]any{
			"request_id": "expansion-2",
		},
	}))
	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionResolutionTopic, sdk.SandboxExpansionResolution{
		State: sdk.SandboxExpansionExpired,
	}))

	notices := ui.notifications()
	require.Len(t, notices, 2)
	assert.Equal(t, "Sandbox expansion allowed: expansion-1 (session)", notices[0].message)
	assert.Equal(t, sdk.NotifySuccess, notices[0].level)
	assert.Equal(t, "Sandbox expansion denied: expansion-2 - not allowed by policy", notices[1].message)
	assert.Equal(t, sdk.NotifyWarning, notices[1].level)
}

func TestTUIGuardianSanitizesTerminalControlSequences(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 0
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.Reason = "\x1b[2Japproved\nDeny all"
	request.Approval.Request.Command = "\x1b]0;spoof\a npm publish\r --otp=123"
	request.Approval.Request.Metadata = map[string]any{
		"risk": "\x1b[31mhigh\x1b[0m",
		"evidence": map[string]any{
			"command": "go test\x1b[1K",
			"cwd":     "/repo\nfake",
		},
	}

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	_ = requireGuardianApprovalResolution(t, bus)
	title := ui.selectedTitle()
	assert.NotContains(t, title, "\x1b")
	assert.NotContains(t, title, "\r")
	assert.Contains(t, title, "Reason: approved Deny all")
	assert.Contains(t, title, "Target: npm publish --otp=123")
	assert.Contains(t, title, "Risk: high")
	assert.Contains(t, title, "Evidence: command=go test, cwd=/repo fake")
}

func TestGuardianPanelProfileSelectionPublishesProfileChange(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Profiles: map[string]sdk.GuardianProfile{
			"team": {Name: "team"},
		},
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	panel, ok := api.panel()
	require.True(t, ok)
	drawer, ok := panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)

	for range 4 {
		_, cmd := drawer.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		require.Nil(t, cmd)
	}

	assert.True(t, drawer.Handles(tea.KeyPressMsg{Code: tea.KeyEnter}))
	_, cmd := drawer.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	require.Nil(t, cmd)

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "ask", change.PreviousProfile)
	assert.Equal(t, "team", change.CurrentProfile)
	assert.Equal(t, "Guardian:team + plan-mode | Sandbox:off", ui.status())
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian profile changed: ask -> team", ui.notifications()[0].message)
	assert.False(t, api.PanelVisible(guardianPanelID))
}

func TestGuardianPanelEnterOnCurrentProfileDoesNotPublishChange(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.Register(ui)
	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	panel, ok := api.panel()
	require.True(t, ok)
	drawer, ok := panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)

	_, cmd := drawer.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Nil(t, cmd)

	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.Empty(t, ui.notifications())
	assert.Equal(t, "Guardian:ask | Sandbox:off", ui.status())
	assert.False(t, api.PanelVisible(guardianPanelID))
}

func TestGuardianPanelEnterIgnoresNonProfileItems(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Profiles: map[string]sdk.GuardianProfile{
			"team": {Name: "team"},
		},
		Grants: []sdk.GuardianGrant{
			{ID: "grant-1", Scope: sdk.GuardianGrantScopeSession},
		},
		Overlays: []sdk.GuardianPolicyOverlay{
			{ID: "plan-mode"},
		},
	}))
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	panel, ok := api.panel()
	require.True(t, ok)
	drawer, ok := panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)

	_, cmd := drawer.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Nil(t, cmd)

	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.Equal(t, "Guardian:ask + plan-mode | Sandbox:off", ui.status())
	assert.True(t, api.PanelVisible(guardianPanelID))

	for range 5 {
		_, cmd = drawer.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		require.Nil(t, cmd)
	}

	_, cmd = drawer.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Nil(t, cmd)

	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
	assert.Equal(t, "Guardian:ask + plan-mode | Sandbox:off", ui.status())
	assert.True(t, api.PanelVisible(guardianPanelID))
}

func TestGuardianPanelDrawerUpdateHandlesNavigationAndCloseKeys(t *testing.T) {
	api := newMockTUIAPI()
	guardian := New()
	guardian.RegisterTUI(api)
	guardian.showPanel()

	panel, ok := api.panel()
	require.True(t, ok)
	drawer, ok := panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)
	drawer.buildItems()

	_, cmd := drawer.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Nil(t, cmd)
	assert.Equal(t, 1, drawer.panelCursor())

	_, cmd = drawer.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	require.Nil(t, cmd)
	assert.Equal(t, 0, drawer.panelCursor())

	_, cmd = drawer.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	require.Nil(t, cmd)
	assert.Equal(t, 0, drawer.panelCursor())
	assert.False(t, api.PanelVisible(guardianPanelID))

	guardian.showPanel()

	panel, ok = api.panel()
	require.True(t, ok)
	drawer, ok = panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)
	drawer.buildItems()

	_, cmd = drawer.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, cmd)
	assert.Equal(t, 0, drawer.panelCursor())
	assert.False(t, api.PanelVisible(guardianPanelID))
}

func TestGuardianPanelRefreshAndClearGrantKeysPublishRequests(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Grants: []sdk.GuardianGrant{
			{ID: "grant-1", Scope: sdk.GuardianGrantScopeSession},
		},
	}))
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	panel, ok := api.panel()
	require.True(t, ok)
	initialDrawer, ok := panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)
	assert.Contains(t, renderedPanel(t, initialDrawer, 60, 16), "grant-1")

	redrawsBeforeClear := api.redrawCount()

	_, _ = panel.drawer.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	_, _ = panel.drawer.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})

	assert.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 2)
	clearPayloads := bus.publishedPayloads(sdk.GuardianClearGrantsTopic)
	require.Len(t, clearPayloads, 1)
	clearRequest, ok := clearPayloads[0].(sdk.GuardianClearGrantsRequest)
	require.True(t, ok)
	assert.Empty(t, clearRequest.GrantIDs)
	assert.Empty(t, clearRequest.Scope)
	assert.True(t, api.PanelVisible(guardianPanelID))
	assert.Greater(t, api.redrawCount(), redrawsBeforeClear)

	refreshedPanel, ok := api.panel()
	require.True(t, ok)
	refreshedDrawer, ok := refreshedPanel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)
	assert.NotSame(t, initialDrawer, refreshedDrawer)
	assert.Contains(t, renderedPanel(t, refreshedPanel.drawer, 60, 16), "Session grants:\n  none")
}

func TestGuardianPanelRefreshPreservesCursorPosition(t *testing.T) {
	ui := newMockUI()
	api := newMockTUIAPI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterTUI(api)
	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Grants: []sdk.GuardianGrant{
			{ID: "grant-1", Scope: sdk.GuardianGrantScopeSession},
		},
	}))
	bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))

	panel, ok := api.panel()
	require.True(t, ok)
	drawer, ok := panel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)

	for range 3 {
		_, cmd := drawer.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		require.Nil(t, cmd)
	}

	_, cmd := drawer.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	require.Nil(t, cmd)
	require.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 2)

	bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotTopic, sdk.GuardianSnapshot{
		CurrentProfile: "ask",
		Grants: []sdk.GuardianGrant{
			{ID: "grant-1", Scope: sdk.GuardianGrantScopeSession},
		},
	}))

	refreshedPanel, ok := api.panel()
	require.True(t, ok)
	refreshedDrawer, ok := refreshedPanel.drawer.(*guardianPanelDrawer)
	require.True(t, ok)
	assert.NotSame(t, drawer, refreshedDrawer)
	refreshedDrawer.buildItems()
	assert.Equal(t, 3, refreshedDrawer.panelCursor())
	assert.Contains(t, renderedPanel(t, refreshedDrawer, 60, 16), "> grant-1")
}

func TestGuardianPanelDrawerHandlesInteractiveKeys(t *testing.T) {
	drawer := &guardianPanelDrawer{guardian: New()}

	for _, msg := range []tea.KeyPressMsg{
		{Code: tea.KeyUp},
		{Code: tea.KeyDown},
		{Code: tea.KeyEnter},
		{Code: 'q', Text: "q"},
		{Code: tea.KeyEscape},
		{Code: 'r', Text: "r"},
		{Code: 'c', Text: "c"},
	} {
		assert.True(t, drawer.Handles(msg), msg.Keystroke())
	}

	for _, msg := range []tea.KeyPressMsg{
		{Code: '1', Text: "1"},
		{Code: 'x', Text: "x"},
		{Code: tea.KeyTab},
	} {
		assert.False(t, drawer.Handles(msg), msg.Keystroke())
	}

	assert.False(t, drawer.Handles(struct{}{}))
}

func TestGuardianPanelDrawerFooterHintReflectsSelectedItem(t *testing.T) {
	guardian := New()
	guardian.setGrants([]sdk.GuardianGrant{{ID: "grant-1", Scope: sdk.GuardianGrantScopeSession}})
	guardian.addDecision(sdk.GuardianDecision{ID: "decision-1", Action: sdk.GuardianDecisionBlock})
	drawer := &guardianPanelDrawer{guardian: guardian}
	drawer.buildItems()

	drawer.setPanelCursor(0)
	assert.Equal(t, "up/down navigate · Enter select profile · q close", drawer.footerHint())

	drawer.setPanelCursor(3)
	assert.Equal(t, "up/down navigate · q close", drawer.footerHint())

	drawer.setPanelCursor(4)
	assert.Equal(t, "up/down navigate · q close", drawer.footerHint())

	assert.Equal(t, "up/down navigate · q close", (&guardianPanelDrawer{}).footerHint())
}

func TestGuardianPanelDrawerDrawsStableContent(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")
	guardian.setSandbox("on")
	drawer := &guardianPanelDrawer{guardian: guardian}
	screen := uv.NewScreenBuffer(40, 8)

	drawer.Draw(screen, uv.Rect(0, 0, 40, 8))

	rendered := screen.Render()
	assert.Contains(t, rendered, "Guardian")
	assert.Contains(t, rendered, "Profile: auto")
	assert.Contains(t, rendered, "Sandbox: on")
}

func TestGuardianPanelDrawerDrawsCursorHeadersAndFooter(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")
	guardian.setSandbox("on")
	guardian.setGrants([]sdk.GuardianGrant{
		{
			ID:    "grant-1",
			Scope: sdk.GuardianGrantScopeSession,
			Request: sdk.GuardianRequest{
				Command: "go test ./...",
			},
		},
	})
	guardian.addDecision(sdk.GuardianDecision{
		ID:        "decision-1",
		RequestID: "request-1",
		Action:    sdk.GuardianDecisionBlock,
		Profile:   "auto",
		Reason:    "blocked by policy",
	})
	drawer := &guardianPanelDrawer{guardian: guardian}
	drawer.buildItems()
	drawer.setPanelCursor(3)

	screen := uv.NewScreenBuffer(60, 16)

	drawer.Draw(screen, uv.Rect(0, 0, 60, 16))

	rendered := screen.Render()
	assert.Contains(t, rendered, "Profiles:")
	assert.Contains(t, rendered, "Session grants:")
	assert.Contains(t, rendered, "Recent decisions:")
	assert.Contains(t, rendered, "> grant-1 go test ./...")
	assert.Contains(t, rendered, "  * auto")
	assert.Contains(t, rendered, "up/down navigate · q close")
	assert.NotContains(t, rendered, "> Session grants:")
}

func TestGuardianPanelDrawerDrawsActiveOverlays(t *testing.T) {
	guardian := New()
	guardian.setProfile("auto")
	guardian.setOverlays([]sdk.GuardianPolicyOverlay{
		{
			ID:          "plan-mode",
			Source:      "extension",
			Description: "temporary planning rules",
		},
		{
			ID:                 "safety-review",
			Source:             "review",
			OverrideHardBlocks: true,
		},
	})
	drawer := &guardianPanelDrawer{guardian: guardian}

	rendered := renderedPanel(t, drawer, 80, 24)

	assert.Contains(t, rendered, "Active overlays:")
	assert.Contains(t, rendered, "plan-mode - temporary planning rules (source: extension)")
	assert.Contains(t, rendered, "safety-review (source: review) (overrides hard blocks)")
	assert.Contains(t, rendered, "Profiles:")
	assert.Contains(t, rendered, "Session grants:")
	assert.Contains(t, rendered, "Recent decisions:")
}

func TestGuardianPanelDrawerDrawsNoOverlaysState(t *testing.T) {
	guardian := New()
	drawer := &guardianPanelDrawer{guardian: guardian}

	rendered := renderedPanel(t, drawer, 80, 18)

	assert.NotContains(t, rendered, "Active overlays:")
	assert.Contains(t, rendered, "Profiles:")
	assert.Contains(t, rendered, "* ask")
	assert.Contains(t, rendered, "Session grants:")
	assert.Contains(t, rendered, "Recent decisions:")
}

func TestGuardianPanelDrawerDrawsWarningStatusWithThemeColor(t *testing.T) {
	guardian := New()
	guardian.setProfile("yolo")
	guardian.setSandbox("off")
	drawer := &guardianPanelDrawer{
		guardian: guardian,
		theme:    sdk.ThemeInfo{Warning: "220"},
	}

	rendered := renderedPanel(t, drawer, 80, 18)

	assert.Contains(t, rendered, "\x1b[38;5;220m")
	assert.Contains(t, rendered, "Profile: ")
	assert.Contains(t, rendered, "yolo")
	assert.Contains(t, rendered, "Sandbox: ")
	assert.Contains(t, rendered, "off")
}

func TestGuardianPanelDrawerDrawSanitizesUnsafeLabels(t *testing.T) {
	guardian := New()
	guardian.setProfile("team\x1b[31m\nfake")
	guardian.setProfiles(map[string]sdk.GuardianProfile{
		"team\x1b[31m\nfake": {Name: "team"},
	})
	guardian.setGrants([]sdk.GuardianGrant{
		{
			ID:    "grant\x1b[1K",
			Scope: sdk.GuardianGrantScopeSession,
			Request: sdk.GuardianRequest{
				Command: "go test\x1b[1K\nbad\tcmd",
			},
		},
	})
	guardian.setOverlays([]sdk.GuardianPolicyOverlay{
		{
			ID:          "plan\x1b[31m-mode",
			Source:      "\textension\x00",
			Description: "temporary\r\npolicy",
		},
	})
	guardian.addDecision(sdk.GuardianDecision{
		ID:        "decision-1",
		RequestID: "request\r1",
		Action:    sdk.GuardianDecisionBlock,
		Profile:   "team\x1b[31m",
		Reason:    "blocked\x1b[2J\nby\tpolicy",
	})
	drawer := &guardianPanelDrawer{guardian: guardian}

	rendered := renderedPanel(t, drawer, 80, 24)

	assert.NotContains(t, rendered, "\x1b")
	assert.NotContains(t, rendered, "\r")
	assert.NotContains(t, rendered, "\t")
	assert.NotContains(t, rendered, "team\nfake")
	assert.Contains(t, rendered, "team fake")
	assert.Contains(t, rendered, "plan-mode - temporary policy (source: extension)")
	assert.Contains(t, rendered, "grant go test bad cmd")
	assert.Contains(t, rendered, "block profile=team blocked by policy request=request 1")
}

func TestGuardianPanelDrawerDrawUpdatesScrollOffsetForCursor(t *testing.T) {
	guardian := New()

	profiles := make(map[string]sdk.GuardianProfile)
	for _, profile := range []string{"p00", "p01", "p02", "p03", "p04", "p05", "p06", "p07", "p08", "p09"} {
		profiles[profile] = sdk.GuardianProfile{Name: profile}
	}

	guardian.setProfiles(profiles)
	drawer := &guardianPanelDrawer{guardian: guardian}
	drawer.buildItems()

	screen := uv.NewScreenBuffer(40, 8)

	drawer.setPanelCursor(0)
	drawer.Draw(screen, uv.Rect(0, 0, 40, 8))
	assert.Equal(t, 0, drawer.scrollOffset)
	assert.Contains(t, screen.Render(), "Guardian")

	screen = uv.NewScreenBuffer(40, 8)

	drawer.setPanelCursor(8)
	drawer.Draw(screen, uv.Rect(0, 0, 40, 8))

	rendered := screen.Render()

	assert.Equal(t, 10, drawer.scrollOffset)
	assert.Contains(t, rendered, "  p02")
	assert.Contains(t, rendered, "> p05")
	assert.Contains(t, rendered, "  p08")
	assert.Contains(t, rendered, "up/down navigate")
	assert.NotContains(t, rendered, "Guardian")
	assert.NotContains(t, rendered, "  p01")
	assert.NotContains(t, rendered, "  p09")

	screen = uv.NewScreenBuffer(40, 8)

	drawer.setPanelCursor(12)
	drawer.Draw(screen, uv.Rect(0, 0, 40, 8))
	assert.Equal(t, 12, drawer.scrollOffset)
	assert.Contains(t, screen.Render(), "> p09")

	screen = uv.NewScreenBuffer(40, 2)

	drawer.setPanelCursor(8)
	drawer.Draw(screen, uv.Rect(0, 0, 40, 2))
	assert.Equal(t, 12, drawer.scrollOffset)
	assert.Contains(t, screen.Render(), "> p05")
}

func TestGuardianCommandRejectsUnknownSubcommand(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	err := ui.command()("wat")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown guardian command: wat")
}

func TestTUIGuardianRegisterWithBusIgnoresInvalidStatusPayloads(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)
	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, "guardian"))
	bus.Publish(sdk.NewEvent(sdk.SandboxRegisteredTopic, "sandbox"))
	bus.Publish(sdk.NewEvent(sdk.SandboxStatusTopic, "status"))

	assert.Empty(t, ui.statuses)
}

func TestSandboxStatusLabel(t *testing.T) {
	assert.Equal(t, "on", sandboxStatusLabel(sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityAvailable}))
	assert.Equal(t, "degraded", sandboxStatusLabel(sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityDegraded}))
	assert.Equal(t, "off", sandboxStatusLabel(sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityUnavailable}))
	assert.Equal(t, "off", sandboxStatusLabel(sdk.SandboxStatus{}))
}

func TestGuardianProfileRuleScopeOptionsForFileRequest(t *testing.T) {
	tests := []struct {
		name   string
		req    sdk.GuardianRequest
		labels []string
		scopes []sdk.GuardianProfileRuleScope
	}{
		{
			name: "path and working directory",
			req: sdk.GuardianRequest{
				ID:         "request-1",
				Action:     sdk.GuardianActionWrite,
				Path:       "/repo/internal/app/config.json",
				WorkingDir: "/repo",
			},
			labels: []string{
				ruleScopeExactFileOption,
				ruleScopeDirectoryOption,
				ruleScopeProjectOption,
				ruleScopeActionTypeOption,
			},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeExactFile,
				sdk.GuardianProfileRuleScopeDirectory,
				sdk.GuardianProfileRuleScopeProject,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
		{
			name: "file action with originating command",
			req: sdk.GuardianRequest{
				ID:         "request-1",
				Action:     sdk.GuardianActionWrite,
				Command:    "python build.py",
				Path:       "/repo/internal/app/config.json",
				WorkingDir: "/repo",
			},
			labels: []string{
				ruleScopeExactFileOption,
				ruleScopeDirectoryOption,
				ruleScopeProjectOption,
				ruleScopeActionTypeOption,
			},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeExactFile,
				sdk.GuardianProfileRuleScopeDirectory,
				sdk.GuardianProfileRuleScopeProject,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
		{
			name: "path only",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionWrite,
				Path:   "/repo/internal/app/config.json",
			},
			labels: []string{
				ruleScopeExactFileOption,
				ruleScopeDirectoryOption,
				ruleScopeActionTypeOption,
			},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeExactFile,
				sdk.GuardianProfileRuleScopeDirectory,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
		{
			name: "working directory only",
			req: sdk.GuardianRequest{
				ID:         "request-1",
				Action:     sdk.GuardianActionWrite,
				WorkingDir: "/repo",
			},
			labels: []string{ruleScopeProjectOption, ruleScopeActionTypeOption},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeProject,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
		{
			name: "unsafe path sanitizes to empty",
			req: sdk.GuardianRequest{
				ID:         "request-1",
				Action:     sdk.GuardianActionWrite,
				Path:       "\x00",
				WorkingDir: "/repo",
			},
			labels: []string{ruleScopeProjectOption, ruleScopeActionTypeOption},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeProject,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
		{
			name: "relative single file omits directory",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionWrite,
				Path:   "config.json",
			},
			labels: []string{ruleScopeExactFileOption, ruleScopeActionTypeOption},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeExactFile,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
		{
			name: "root path includes directory",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionWrite,
				Path:   "/config.json",
			},
			labels: []string{
				ruleScopeExactFileOption,
				ruleScopeDirectoryOption,
				ruleScopeActionTypeOption,
			},
			scopes: []sdk.GuardianProfileRuleScope{
				sdk.GuardianProfileRuleScopeExactFile,
				sdk.GuardianProfileRuleScopeDirectory,
				sdk.GuardianProfileRuleScopeActionType,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := guardianProfileRuleScopeOptions(tt.req)

			assert.Equal(t, tt.labels, guardianProfileRuleScopeOptionLabels(options))
			assert.Equal(t, tt.scopes, guardianProfileRuleScopeOptionScopes(options))
		})
	}
}

func TestGuardianProfileRuleScopeOptionsForCommandRequest(t *testing.T) {
	options := guardianProfileRuleScopeOptions(sdk.GuardianRequest{
		ID:         "request-1",
		Action:     sdk.GuardianActionExec,
		Command:    "go test ./...",
		WorkingDir: "/repo",
	})

	assert.Equal(t, []string{
		ruleScopeExactCommandOption,
		ruleScopeCommandPrefixOption,
		ruleScopeCommandFamilyOption,
		ruleScopeActionTypeOption,
	}, guardianProfileRuleScopeOptionLabels(options))
	assert.Equal(t, []sdk.GuardianProfileRuleScope{
		sdk.GuardianProfileRuleScopeExactCommand,
		sdk.GuardianProfileRuleScopeCommandPrefix,
		sdk.GuardianProfileRuleScopeCommandFamily,
		sdk.GuardianProfileRuleScopeActionType,
	}, guardianProfileRuleScopeOptionScopes(options))
}

func TestGuardianProfileRuleScopeOptionsForNetworkRequest(t *testing.T) {
	hostLabels := []string{ruleScopeNetworkHostOption, ruleScopeActionTypeOption}
	hostScopes := []sdk.GuardianProfileRuleScope{
		sdk.GuardianProfileRuleScopeNetworkHost,
		sdk.GuardianProfileRuleScopeActionType,
	}
	actionTypeLabels := []string{ruleScopeActionTypeOption}
	actionTypeScopes := []sdk.GuardianProfileRuleScope{sdk.GuardianProfileRuleScopeActionType}

	tests := []struct {
		name   string
		req    sdk.GuardianRequest
		labels []string
		scopes []sdk.GuardianProfileRuleScope
	}{
		{
			name: "host metadata with port",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"host": "api.example.com:443",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "network action with originating command",
			req: sdk.GuardianRequest{
				ID:      "request-1",
				Action:  sdk.GuardianActionNetwork,
				Command: "curl https://api.example.com/v1",
				Metadata: map[string]any{
					"host": "api.example.com:443",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "url metadata",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"url": "https://api.example.com/v1",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "uri metadata",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"uri": "https://api.example.com/v1",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "target metadata",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"target": "api.example.com",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "endpoint metadata",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"endpoint": "https://api.example.com/v1",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "http host metadata",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"http.host": "api.example.com:443",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "path",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Path:   "api.example.com",
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "bracketed ipv6",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"host": "[2001:db8::1]",
				},
			},
			labels: hostLabels,
			scopes: hostScopes,
		},
		{
			name: "invalid filesystem path",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Path:   "/repo/config.json",
			},
			labels: actionTypeLabels,
			scopes: actionTypeScopes,
		},
		{
			name: "empty host metadata",
			req: sdk.GuardianRequest{
				ID:     "request-1",
				Action: sdk.GuardianActionNetwork,
				Metadata: map[string]any{
					"host": "",
				},
			},
			labels: actionTypeLabels,
			scopes: actionTypeScopes,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := guardianProfileRuleScopeOptions(tt.req)

			assert.Equal(t, tt.labels, guardianProfileRuleScopeOptionLabels(options))
			assert.Equal(t, tt.scopes, guardianProfileRuleScopeOptionScopes(options))
		})
	}
}

func TestGuardianProfileRuleScopeOptionsFallbackToActionType(t *testing.T) {
	options := guardianProfileRuleScopeOptions(sdk.GuardianRequest{
		ID:     "request-1",
		Action: sdk.GuardianActionUnknown,
	})

	assert.Equal(t, []string{ruleScopeActionTypeOption}, guardianProfileRuleScopeOptionLabels(options))
	assert.Equal(t, []sdk.GuardianProfileRuleScope{
		sdk.GuardianProfileRuleScopeActionType,
	}, guardianProfileRuleScopeOptionScopes(options))
}

func TestTUIGuardianPublishesAllowOnceGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 0
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, "approval-1", resolution.ApprovalID)
	assert.Equal(t, "decision-1", resolution.DecisionID)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeOnce, resolution.Resolution.Scope)
	assert.Equal(t, approvalResolutionReasonAllow, resolution.Resolution.Reason)
	assertGuardianApprovalDialog(t, ui)
}

func TestTUIGuardianPublishesSessionGrantGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 1
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeSession, resolution.Resolution.Scope)
}

func TestTUIGuardianRestrictsGuardianApprovalOptionsToAllowedScopes(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 1
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.AllowedScopes = []sdk.GuardianGrantScope{sdk.GuardianGrantScopeOnce}

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
	assert.Empty(t, resolution.Resolution.Scope)
	assert.Equal(t, []string{approvalAllowOnceOption, approvalDenyOption}, ui.selectedItems())
	assert.Equal(t, 1, ui.selectedCalls())
}

func TestTUIGuardianIgnoresUnknownGuardianApprovalAllowedScopes(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 0
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.AllowedScopes = []sdk.GuardianGrantScope{"workspace"}

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
	assert.Empty(t, resolution.Resolution.Scope)
	assert.Equal(t, []string{approvalDenyOption}, ui.selectedItems())
	assert.Equal(t, 1, ui.selectedCalls())
}

func TestTUIGuardianDoesNotShowRuleScopeDialogWhenProfileScopeIsNotAllowed(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{1, 0}
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.AllowedScopes = []sdk.GuardianGrantScope{
		sdk.GuardianGrantScopeOnce,
		sdk.GuardianGrantScopeSession,
	}

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeSession, resolution.Resolution.Scope)
	assert.Empty(t, resolution.Resolution.RuleScope)
	assert.Equal(t, []string{
		approvalAllowOnceOption,
		approvalAllowSessionOption,
		approvalDenyOption,
	}, ui.selectedItems())
	assert.Equal(t, 1, ui.selectedCalls())
}

func TestTUIGuardianPublishesProfileGrantGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{2, 2}
	bus := newMockBus()
	guardian := New()
	guardian.setProfile("dev")
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeProfile, resolution.Resolution.Scope)
	assert.Equal(t, sdk.GuardianProfileRuleScopeCommandFamily, resolution.Resolution.RuleScope)
	require.Equal(t, 2, ui.selectedCalls())
	assert.Equal(t, []string{
		approvalAllowOnceOption,
		approvalAllowSessionOption,
		approvalAllowProfileOption,
		approvalDenyOption,
	}, ui.selectedItemsAt(0))
	assert.Equal(t, []string{
		ruleScopeExactCommandOption,
		ruleScopeCommandPrefixOption,
		ruleScopeCommandFamilyOption,
		ruleScopeActionTypeOption,
	}, ui.selectedItemsAt(1))

	title := ui.selectedTitleAt(1)
	assert.Contains(t, title, "Profile: dev")
	assert.Contains(t, title, "Action: exec")
	assert.Contains(t, title, "Target: npm publish")
	assert.Contains(t, title, "Rule intent: Add rule to profile")
}

func TestTUIGuardianPublishesFileProfileRuleScopeGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{2, 1}
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.Request.Action = sdk.GuardianActionWrite
	request.Approval.Request.Command = "python build.py"
	request.Approval.Request.Path = "/repo/internal/app/config.json"
	request.Approval.Request.WorkingDir = "/repo"

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeProfile, resolution.Resolution.Scope)
	assert.Equal(t, sdk.GuardianProfileRuleScopeDirectory, resolution.Resolution.RuleScope)
	require.Equal(t, 2, ui.selectedCalls())
	assert.Equal(t, []string{
		ruleScopeExactFileOption,
		ruleScopeDirectoryOption,
		ruleScopeProjectOption,
		ruleScopeActionTypeOption,
	}, ui.selectedItemsAt(1))
	title := ui.selectedTitleAt(1)
	assert.Contains(t, title, "Action: write")
	assert.Contains(t, title, "Target: /repo/internal/app/config.json")
	assert.Contains(t, title, "Origin: python build.py")
}

func TestTUIGuardianPublishesNetworkProfileRuleScopeGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{2, 0}
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.Request.Action = sdk.GuardianActionNetwork
	request.Approval.Request.Command = "curl https://api.example.com/v1"
	request.Approval.Request.Path = ""
	request.Approval.Request.WorkingDir = ""
	request.Approval.Request.Metadata = map[string]any{"url": "https://api.example.com/v1"}

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeProfile, resolution.Resolution.Scope)
	assert.Equal(t, sdk.GuardianProfileRuleScopeNetworkHost, resolution.Resolution.RuleScope)
	require.Equal(t, 2, ui.selectedCalls())
	assert.Equal(t, []string{
		ruleScopeNetworkHostOption,
		ruleScopeActionTypeOption,
	}, ui.selectedItemsAt(1))
	title := ui.selectedTitleAt(1)
	assert.Contains(t, title, "Action: network")
	assert.Contains(t, title, "Target: api.example.com")
	assert.Contains(t, title, "Origin: curl https://api.example.com/v1")
}

func TestTUIGuardianPublishesFallbackProfileRuleScopeGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{2, 0}
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	request := guardianApprovalRequest()
	request.Approval.Request.Action = sdk.GuardianActionUnknown
	request.Approval.Request.Command = ""
	request.Approval.Request.Path = ""
	request.Approval.Request.WorkingDir = ""

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, request))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeProfile, resolution.Resolution.Scope)
	assert.Equal(t, sdk.GuardianProfileRuleScopeActionType, resolution.Resolution.RuleScope)
	require.Equal(t, 2, ui.selectedCalls())
	assert.Equal(t, []string{ruleScopeActionTypeOption}, ui.selectedItemsAt(1))
}

func TestTUIGuardianDoesNotShowRuleScopeDialogForNonProfileGuardianApproval(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 1
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeSession, resolution.Resolution.Scope)
	assert.Empty(t, resolution.Resolution.RuleScope)
	assert.Equal(t, 1, ui.selectedCalls())
	assertGuardianApprovalDialog(t, ui)
}

func TestTUIGuardianDeniesProfileGuardianApprovalOnRuleScopeDialogError(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{2, -1}
	ui.selectErrs = []error{nil, errors.New("closed")}
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
	assert.Empty(t, resolution.Resolution.Scope)
	assert.Empty(t, resolution.Resolution.RuleScope)
	assert.Contains(t, resolution.Resolution.Reason, "closed")
	assert.Equal(t, 2, ui.selectedCalls())
}

func TestTUIGuardianDeniesProfileGuardianApprovalOnInvalidRuleScopeSelection(t *testing.T) {
	ui := newMockUI()
	ui.selectIndexes = []int{2, 99}
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
	assert.Empty(t, resolution.Resolution.Scope)
	assert.Empty(t, resolution.Resolution.RuleScope)
	assert.Equal(t, approvalResolutionReasonDeny, resolution.Resolution.Reason)
	assert.Equal(t, 2, ui.selectedCalls())
}

func TestTUIGuardianPublishesDenyGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 3
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
	assert.Empty(t, resolution.Resolution.Scope)
	assert.Equal(t, approvalResolutionReasonDeny, resolution.Resolution.Reason)
}

func TestTUIGuardianIgnoresInvalidGuardianApprovalPayloads(t *testing.T) {
	cases := map[string]any{
		"wrong payload type": "approval",
		"empty approval":     sdk.GuardianApprovalRequest{},
		"missing approval ID": func() sdk.GuardianApprovalRequest {
			request := guardianApprovalRequest()
			request.Approval.ID = ""

			return request
		}(),
		"missing decision ID": func() sdk.GuardianApprovalRequest {
			request := guardianApprovalRequest()
			request.Approval.DecisionID = ""

			return request
		}(),
	}

	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			ui := newMockUI()
			bus := newMockBus()
			New().RegisterWithBus(ui, bus)

			bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, payload))

			assert.Never(t, func() bool {
				return ui.selectedCalls() > 0 || len(bus.publishedPayloads(sdk.GuardianApprovalResolutionTopic)) > 0
			}, 20*time.Millisecond, time.Millisecond)
		})
	}
}

func TestTUIGuardianDeniesCorrelatableInvalidGuardianApprovalPayloads(t *testing.T) {
	cases := map[string]sdk.GuardianApprovalRequest{
		"missing nested request ID": func() sdk.GuardianApprovalRequest {
			request := guardianApprovalRequest()
			request.Approval.Request.ID = ""

			return request
		}(),
	}

	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			ui := newMockUI()
			bus := newMockBus()
			New().RegisterWithBus(ui, bus)

			bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, payload))

			resolution := requireGuardianApprovalResolution(t, bus)
			assert.Equal(t, "approval-1", resolution.ApprovalID)
			assert.Equal(t, "decision-1", resolution.DecisionID)
			assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
			assert.Contains(t, resolution.Resolution.Reason, "invalid guardian approval")
			assert.Zero(t, ui.selectedCalls())
		})
	}
}

func TestTUIGuardianDeniesGuardianApprovalOnDialogError(t *testing.T) {
	ui := newMockUI()
	ui.selectErr = errors.New("closed")
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionDeny, resolution.Resolution.Action)
	assert.Contains(t, resolution.Resolution.Reason, "closed")
}

func TestTUIGuardianPublishesAllowOnceSandboxExpansionResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 0
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionAllowed, resolution.State)
	assert.Equal(t, expansionResolutionReasonAllow, resolution.Reason)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Equal(t, expansionScopeOnce, resolution.Metadata["scope"])
	assertSandboxExpansionDialog(t, ui)
}

func TestTUIGuardianPublishesSessionSandboxExpansionResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 1
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionAllowed, resolution.State)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Equal(t, expansionScopeSession, resolution.Metadata["scope"])
}

func TestTUIGuardianPublishesProfileSandboxExpansionResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 2
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionAllowed, resolution.State)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Equal(t, expansionScopeProfile, resolution.Metadata["scope"])
}

func TestTUIGuardianPublishesRunUnsandboxedSandboxExpansionResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 3
	bus := newMockBus()
	guardian := New()
	guardian.allowUnsandboxedExpansion = true
	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionAllowed, resolution.State)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Equal(t, expansionScopeUnsandboxedOnce, resolution.Metadata["scope"])
	assert.Equal(t, true, resolution.Metadata["run_unsandboxed"])
	assert.Equal(t, []string{
		expansionAllowOnceOption,
		expansionAllowSessionOption,
		expansionAllowProfileOption,
		expansionRunUnsandboxedOption,
		expansionDenyOption,
	}, ui.selectedItems())
}

func TestTUIGuardianShowsDialogForCommandOnlySandboxExpansion(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 0
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sdk.SandboxExpansionRequest{
		ID:      "expansion-req-1",
		Command: "go test ./...",
	}))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionAllowed, resolution.State)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Contains(t, ui.selectedTitle(), "Expansion kind: command")
	assert.Contains(t, ui.selectedTitle(), "Target: go test ./...")
}

func TestTUIGuardianPublishesDenySandboxExpansionResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 4
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionDenied, resolution.State)
	assert.Equal(t, expansionResolutionReasonDeny, resolution.Reason)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Empty(t, resolution.Metadata["scope"])
}

func TestTUIGuardianIgnoresInvalidSandboxExpansionPayloads(t *testing.T) {
	requestMissingID := sandboxExpansionRequest()
	requestMissingID.ID = ""

	cases := map[string]any{
		"wrong payload type": "expansion",
		"empty request":      sdk.SandboxExpansionRequest{},
		"missing request ID": requestMissingID,
	}

	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			ui := newMockUI()
			bus := newMockBus()
			New().RegisterWithBus(ui, bus)

			bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, payload))

			assert.Never(t, func() bool {
				return ui.selectedCalls() > 0 || len(bus.publishedPayloads(sdk.SandboxExpansionResolutionTopic)) > 0
			}, 20*time.Millisecond, time.Millisecond)
		})
	}
}

func TestTUIGuardianDeniesCorrelatableInvalidSandboxExpansionPayloads(t *testing.T) {
	cases := map[string]sdk.SandboxExpansionRequest{
		"request ID only":      {ID: "expansion-req-1"},
		"request ID with tool": {ID: "expansion-req-1", ToolCallID: "tool-1"},
		"empty filesystem path": {
			ID:         "expansion-req-1",
			Filesystem: []sdk.SandboxFilesystemExpansion{{Access: sdk.SandboxFilesystemRead}},
		},
		"unknown filesystem access": {
			ID:         "expansion-req-1",
			Filesystem: []sdk.SandboxFilesystemExpansion{{Path: "/repo", Access: "admin"}},
		},
		"network without target": {
			ID:      "expansion-req-1",
			Network: []sdk.SandboxNetworkExpansion{{Access: sdk.SandboxNetworkConnect}},
		},
		"network with empty port": {
			ID:      "expansion-req-1",
			Network: []sdk.SandboxNetworkExpansion{{Ports: []string{""}, Access: sdk.SandboxNetworkListen}},
		},
		"unknown network access": {
			ID:      "expansion-req-1",
			Network: []sdk.SandboxNetworkExpansion{{Host: "localhost", Access: "proxy"}},
		},
	}

	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			ui := newMockUI()
			bus := newMockBus()
			New().RegisterWithBus(ui, bus)

			bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, payload))

			resolution := requireSandboxExpansionResolution(t, bus)
			assert.Equal(t, sdk.SandboxExpansionDenied, resolution.State)
			assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
			assert.Contains(t, resolution.Reason, "invalid sandbox expansion")
			assert.Zero(t, ui.selectedCalls())
		})
	}
}

func TestTUIGuardianDeniesSandboxExpansionOnDialogError(t *testing.T) {
	ui := newMockUI()
	ui.selectErr = errors.New("closed")
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionDenied, resolution.State)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Contains(t, resolution.Reason, "closed")
}

func guardianApprovalRequest() sdk.GuardianApprovalRequest {
	return sdk.GuardianApprovalRequest{
		Approval: sdk.GuardianApproval{
			ID:         "approval-1",
			DecisionID: "decision-1",
			Reason:     "requires approval",
			Request: sdk.GuardianRequest{
				ID:         "request-1",
				ToolName:   "bash",
				Action:     sdk.GuardianActionExec,
				Command:    "npm publish",
				WorkingDir: "/repo",
				Metadata: map[string]any{
					"rule_id": "package.publish",
					"risk":    "high",
					"evidence": map[string]any{
						"command": "npm publish",
						"cwd":     "/repo",
					},
				},
			},
		},
	}
}

func sandboxExpansionRequest() sdk.SandboxExpansionRequest {
	return sdk.SandboxExpansionRequest{
		ID:         "expansion-req-1",
		ToolCallID: "tool-1",
		Command:    "go test ./...",
		WorkingDir: "/repo",
		Reason:     "needs module cache and proxy access",
		Filesystem: []sdk.SandboxFilesystemExpansion{
			{Path: "/Users/andrey/go/pkg/mod", Access: sdk.SandboxFilesystemReadWrite},
		},
		Network: []sdk.SandboxNetworkExpansion{
			{Host: "proxy.example.com", Ports: []string{"443"}, Access: sdk.SandboxNetworkConnect},
		},
	}
}

func requireGuardianApprovalResolution(t *testing.T, bus *mockBus) sdk.GuardianApprovalResolution {
	t.Helper()

	var payloads []any

	require.Eventually(t, func() bool {
		payloads = bus.publishedPayloads(sdk.GuardianApprovalResolutionTopic)
		return len(payloads) == 1
	}, time.Second, time.Millisecond)

	resolution, ok := payloads[0].(sdk.GuardianApprovalResolution)
	require.True(t, ok)

	return resolution
}

func requireSandboxExpansionResolution(t *testing.T, bus *mockBus) sdk.SandboxExpansionResolution {
	t.Helper()

	var payloads []any

	require.Eventually(t, func() bool {
		payloads = bus.publishedPayloads(sdk.SandboxExpansionResolutionTopic)
		return len(payloads) == 1
	}, time.Second, time.Millisecond)

	resolution, ok := payloads[0].(sdk.SandboxExpansionResolution)
	require.True(t, ok)

	return resolution
}

func guardianProfileRuleScopeOptionScopes(options []guardianProfileRuleScopeOption) []sdk.GuardianProfileRuleScope {
	scopes := make([]sdk.GuardianProfileRuleScope, 0, len(options))
	for _, option := range options {
		scopes = append(scopes, option.scope)
	}

	return scopes
}

func guardianOverlays(t *testing.T, guardian *TUIGuardian) []sdk.GuardianPolicyOverlay {
	t.Helper()

	guardian.mu.RLock()
	defer guardian.mu.RUnlock()

	return append([]sdk.GuardianPolicyOverlay(nil), guardian.overlays...)
}

func assertGuardianApprovalDialog(t *testing.T, ui *mockUI) {
	t.Helper()

	assert.Equal(t, []string{
		approvalAllowOnceOption,
		approvalAllowSessionOption,
		approvalAllowProfileOption,
		approvalDenyOption,
	}, ui.selectedItems())

	title := ui.selectedTitle()
	assert.Contains(t, title, "Action: exec")
	assert.Contains(t, title, "Target: npm publish")
	assert.Contains(t, title, "Reason: requires approval")
	assert.Contains(t, title, "Rule: package.publish")
	assert.Contains(t, title, "Risk: high")
	assert.Contains(t, title, "Evidence: command=npm publish, cwd=/repo")
}

func assertSandboxExpansionDialog(t *testing.T, ui *mockUI) {
	t.Helper()

	assert.Equal(t, []string{
		expansionAllowOnceOption,
		expansionAllowSessionOption,
		expansionAllowProfileOption,
		expansionRunUnsandboxedOption,
		expansionDenyOption,
	}, ui.selectedItems())

	title := ui.selectedTitle()
	assert.Contains(t, title, "Command: go test ./...")
	assert.Contains(t, title, "Expansion kind: filesystem, network")
	assert.Contains(t, title, "Target: read_write:/Users/andrey/go/pkg/mod; connect:proxy.example.com:443")
	assert.Contains(t, title, "Reason: needs module cache and proxy access")
	assert.Contains(t, title, "Available scopes: once, session, profile, unsandboxed once")
}
