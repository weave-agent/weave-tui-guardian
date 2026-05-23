package tuiguardian

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weave-agent/weave/sdk"
)

type mockUI struct {
	mu        sync.Mutex
	statuses  map[string]string
	commands  map[string]func(string) error
	renderers map[string]sdk.ToolRenderer
	bindings  []sdk.Keybinding
	notices   []mockNotice

	selectTitle string
	selectItems []string
	selectIndex int
	selectErr   error
	selectCalls int
}

type mockNotice struct {
	message string
	level   sdk.NotifyLevel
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

	m.selectTitle = title
	m.selectItems = append([]string(nil), items...)
	m.selectCalls++
	return m.selectIndex, m.selectErr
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
	mu       sync.Mutex
	handlers map[string][]sdk.Handler
	events   []sdk.Event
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
		_ = handler(ev)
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

func (m *mockUI) status(key string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.statuses[key]
}

func (m *mockUI) command(name string) func(string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.commands[name]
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

func (m *mockUI) selectedCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.selectCalls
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

func TestTUIGuardianRegisterAddsGuardianKeybinding(t *testing.T) {
	ui := newMockUI()

	New().Register(ui)

	require.Len(t, ui.keybindings(), 1)
	assert.Equal(t, guardianPanelOpenTopic, ui.keybindings()[0].Name)
	assert.Equal(t, []string{"ctrl+s"}, ui.keybindings()[0].Keys)
	assert.Equal(t, "Open Guardian panel", ui.keybindings()[0].Description)
}

func TestTUIGuardianRegisterWithBusUpdatesInitialGuardianAndSandboxStatus(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()

	guardian.RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianRegisteredTopic, &mockGuardian{
		snapshot: sdk.GuardianSnapshot{CurrentProfile: "auto"},
	}))
	assert.Equal(t, "G:auto | SB:off", ui.status(statusKey))

	bus.Publish(sdk.NewEvent(sdk.SandboxRegisteredTopic, &mockSandboxer{
		status: sdk.SandboxStatus{Availability: sdk.SandboxAvailabilityAvailable},
	}))
	assert.Equal(t, "G:auto | SB:on", ui.status(statusKey))
}

func TestTUIGuardianRegisterWithBusRegistersGuardianCommand(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()

	New().RegisterWithBus(ui, bus)

	require.NotNil(t, ui.command(guardianCommand))
}

func TestGuardianCommandOpensPanelRequestsSnapshotAndShowsSummary(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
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
	}))

	require.NoError(t, ui.command(guardianCommand)(""))

	assert.Len(t, bus.publishedPayloads(guardianPanelOpenTopic), 1)
	assert.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 1)
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian auto; sandbox off; 1 session grant(s)", ui.notifications()[0].message)
}

func TestGuardianProfileCommandPublishesProfileChange(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)

	require.NoError(t, ui.command(guardianCommand)("profile yolo"))

	payloads := bus.publishedPayloads(sdk.GuardianProfileChangeTopic)
	require.Len(t, payloads, 1)
	change, ok := payloads[0].(sdk.GuardianProfileChange)
	require.True(t, ok)
	assert.Equal(t, "ask", change.PreviousProfile)
	assert.Equal(t, "yolo", change.CurrentProfile)
	assert.Equal(t, "G:yolo | SB:off", ui.status(statusKey))
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian profile: yolo", ui.notifications()[0].message)
}

func TestGuardianProfileCommandRequiresName(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	err := ui.command(guardianCommand)("profile")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "usage: /guardian profile <name>")
	assert.Empty(t, bus.publishedPayloads(sdk.GuardianProfileChangeTopic))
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

	require.NoError(t, ui.command(guardianCommand)("grants"))

	assert.Len(t, bus.publishedPayloads(sdk.GuardianSnapshotRequestTopic), 1)
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian grants: grant-1 npm install", ui.notifications()[0].message)
}

func TestGuardianClearGrantsCommandPublishesClearRequest(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	guardian := New()
	guardian.RegisterWithBus(ui, bus)

	require.NoError(t, ui.command(guardianCommand)("clear-grants"))

	payloads := bus.publishedPayloads(sdk.GuardianClearGrantsTopic)
	require.Len(t, payloads, 1)
	clear, ok := payloads[0].(sdk.GuardianClearGrantsRequest)
	require.True(t, ok)
	assert.Empty(t, clear.GrantIDs)
	assert.Empty(t, clear.Scope)
	require.NotEmpty(t, ui.notifications())
	assert.Equal(t, "Guardian grants cleared", ui.notifications()[0].message)
}

func TestGuardianCommandRejectsUnknownSubcommand(t *testing.T) {
	ui := newMockUI()
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	err := ui.command(guardianCommand)("wat")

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

func TestTUIGuardianPublishesProfileGrantGuardianApprovalResolution(t *testing.T) {
	ui := newMockUI()
	ui.selectIndex = 2
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, guardianApprovalRequest()))

	resolution := requireGuardianApprovalResolution(t, bus)
	assert.Equal(t, sdk.GuardianResolutionAllow, resolution.Resolution.Action)
	assert.Equal(t, sdk.GuardianGrantScopeProfile, resolution.Resolution.Scope)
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
	ui := newMockUI()
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, "approval"))
	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, sdk.GuardianApprovalRequest{}))
	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalRequestTopic, sdk.GuardianApprovalRequest{
		Approval: sdk.GuardianApproval{
			ID:         "approval-1",
			DecisionID: "decision-1",
		},
	}))

	assert.Never(t, func() bool {
		return ui.selectedCalls() > 0 || len(bus.publishedPayloads(sdk.GuardianApprovalResolutionTopic)) > 0
	}, 20*time.Millisecond, time.Millisecond)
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
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sandboxExpansionRequest()))

	resolution := requireSandboxExpansionResolution(t, bus)
	assert.Equal(t, sdk.SandboxExpansionAllowed, resolution.State)
	assert.Equal(t, "expansion-req-1", resolution.Metadata["request_id"])
	assert.Equal(t, expansionScopeUnsandboxedOnce, resolution.Metadata["scope"])
	assert.Equal(t, true, resolution.Metadata["run_unsandboxed"])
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
	ui := newMockUI()
	bus := newMockBus()
	New().RegisterWithBus(ui, bus)

	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, "expansion"))
	bus.Publish(sdk.NewEvent(sdk.SandboxExpansionRequestTopic, sdk.SandboxExpansionRequest{}))

	assert.Never(t, func() bool {
		return ui.selectedCalls() > 0 || len(bus.publishedPayloads(sdk.SandboxExpansionResolutionTopic)) > 0
	}, 20*time.Millisecond, time.Millisecond)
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
