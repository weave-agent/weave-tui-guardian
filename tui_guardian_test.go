package tuiguardian

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weave-agent/weave/sdk"
)

type mockUI struct {
	statuses  map[string]string
	commands  map[string]func(string) error
	renderers map[string]sdk.ToolRenderer
	bindings  []sdk.Keybinding
}

func newMockUI() *mockUI {
	return &mockUI{
		statuses:  make(map[string]string),
		commands:  make(map[string]func(string) error),
		renderers: make(map[string]sdk.ToolRenderer),
	}
}

func (m *mockUI) Select(string, []string, ...sdk.SelectOption) (int, error) {
	return -1, nil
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
	m.statuses[key] = text
}

func (m *mockUI) Notify(string) {}

func (m *mockUI) NotifyTyped(string, sdk.NotifyLevel) {}

func (m *mockUI) ShowError(string) {}

func (m *mockUI) SetWorking(string) {}

func (m *mockUI) ClearWorking() {}

func (m *mockUI) RegisterCommand(name string, handler func(string) error) {
	m.commands[name] = handler
}

func (m *mockUI) RegisterRenderer(toolName string, renderer sdk.ToolRenderer) {
	m.renderers[toolName] = renderer
}

func (m *mockUI) RegisterKeybinding(kb sdk.Keybinding) {
	m.bindings = append(m.bindings, kb)
}

func (m *mockUI) SetTheme(string) error {
	return nil
}

func (m *mockUI) ListThemes() []string {
	return nil
}

type mockGuardian struct {
	snapshot sdk.GuardianSnapshot
}

func (m *mockGuardian) Decide(context.Context, sdk.GuardianRequest) (sdk.GuardianDecision, error) {
	return sdk.GuardianDecision{}, nil
}

func (m *mockGuardian) Resolve(context.Context, string, sdk.GuardianResolution) error {
	return nil
}

func (m *mockGuardian) Snapshot(context.Context) (sdk.GuardianSnapshot, error) {
	return m.snapshot, nil
}

type mockSandboxer struct {
	status sdk.SandboxStatus
}

func (m *mockSandboxer) WrapCommand(context.Context, sdk.SandboxCommandRequest) (sdk.SandboxCommand, error) {
	return sdk.SandboxCommand{}, nil
}

func (m *mockSandboxer) Status(context.Context) (sdk.SandboxStatus, error) {
	return m.status, nil
}

func (m *mockSandboxer) RequestExpansion(context.Context, sdk.SandboxExpansionRequest) (sdk.SandboxExpansion, error) {
	return sdk.SandboxExpansion{}, nil
}

func (m *mockSandboxer) ResolveExpansion(context.Context, string, sdk.SandboxExpansionResolution) error {
	return nil
}

type mockBus struct {
	handlers map[string][]sdk.Handler
	events   []sdk.Event
}

func newMockBus() *mockBus {
	return &mockBus{handlers: make(map[string][]sdk.Handler)}
}

func (m *mockBus) Publish(ev sdk.Event) {
	m.events = append(m.events, ev)
	for _, handler := range m.handlers[ev.Topic] {
		_ = handler(ev)
	}
}

func (m *mockBus) On(topic string, handler sdk.Handler) {
	m.handlers[topic] = append(m.handlers[topic], handler)
}

func (m *mockBus) OnAll(sdk.Handler) {}

func (m *mockBus) Off(sdk.Handler) {}

func (m *mockBus) Close() error {
	return nil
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

func TestTUIGuardianRegisterSetsInitialStatus(t *testing.T) {
	ui := newMockUI()

	New().Register(ui)

	assert.Equal(t, "G:ask | SB:off", ui.statuses[statusKey])
}

func TestTUIGuardianRegisterWithBusUpdatesInitialGuardianAndSandboxStatus(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, &mockGuardian{
		snapshot: sdk.GuardianSnapshot{CurrentProfile: "auto"},
	}))
	assert.Equal(t, "G:auto | SB:off", ui.statuses[statusKey])

	bus.Publish(sdk.NewEvent(sdk.SandboxRegisteredTopic, &mockSandboxer{
		status: sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityAvailable},
	}))
	assert.Equal(t, "G:auto | SB:on", ui.statuses[statusKey])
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
