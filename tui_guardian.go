package tuiguardian

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/weave-agent/weave/sdk"
)

const (
	extensionName = "tui-guardian"

	defaultGuardianProfile = "ask"
	defaultSandboxState    = "off"

	statusKey       = "guardian"
	guardianCommand = "guardian"

	guardianPanelOpenTopic = "guardian.panel.open"

	approvalAllowOnceOption       = "Allow once"
	approvalAllowSessionOption    = "Allow similar for session"
	approvalAllowProfileOption    = "Add rule to profile"
	approvalDenyOption            = "Deny"
	approvalResolutionReasonAllow = "approved from guardian dialog"
	approvalResolutionReasonDeny  = "denied from guardian dialog"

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
	mu     sync.RWMutex
	status guardianStatus
	grants []sdk.GuardianGrant
}

func init() {
	sdk.RegisterUIExtension(extensionName, func(_ sdk.Config, _ sdk.PreferenceReader, _ struct{}) (sdk.UIExtension, error) {
		return New(), nil
	})
}

// New returns a guardian UI extension with conservative initial status.
func New() *TUIGuardian {
	return &TUIGuardian{
		status: guardianStatus{
			profile: defaultGuardianProfile,
			sandbox: defaultSandboxState,
		},
	}
}

// Name returns the extension name used by SDK UI extension discovery.
func (g *TUIGuardian) Name() string { return extensionName }

// Register wires the initial guardian status pill into the TUI.
func (g *TUIGuardian) Register(ui sdk.UI) {
	ui.SetStatus(statusKey, g.statusText())
	ui.RegisterKeybinding(sdk.Keybinding{
		Name:        guardianPanelOpenTopic,
		Keys:        []string{"ctrl+s"},
		Description: "Open Guardian panel",
	})
}

// RegisterWithBus updates cached initial state from typed guardian and sandbox
// registration/status events.
func (g *TUIGuardian) RegisterWithBus(ui sdk.UI, bus sdk.Bus) {
	ui.RegisterCommand(guardianCommand, g.guardianCommandHandler(ui, bus))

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

		snapshot, err := guardian.Snapshot(context.Background())
		if err != nil {
			return nil
		}
		g.setProfile(snapshot.CurrentProfile)
		g.setGrants(snapshot.Grants)
		ui.SetStatus(statusKey, g.statusText())

		return nil
	})

	bus.On(sdk.GuardianSnapshotTopic, func(ev sdk.Event) error {
		snapshot, ok := ev.Payload.(sdk.GuardianSnapshot)
		if !ok {
			return nil
		}
		g.setProfile(snapshot.CurrentProfile)
		g.setGrants(snapshot.Grants)
		ui.SetStatus(statusKey, g.statusText())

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
			return nil
		}
		g.setSandbox(sandboxStatusLabel(status))
		ui.SetStatus(statusKey, g.statusText())

		return nil
	})

	bus.On(sdk.SandboxStatusTopic, func(ev sdk.Event) error {
		status, ok := ev.Payload.(sdk.SandboxStatus)
		if !ok {
			return nil
		}
		g.setSandbox(sandboxStatusLabel(status))
		ui.SetStatus(statusKey, g.statusText())

		return nil
	})
}

func (g *TUIGuardian) guardianCommandHandler(ui sdk.UI, bus sdk.Bus) func(string) error {
	return func(args string) error {
		fields := strings.Fields(args)
		if len(fields) == 0 {
			bus.Publish(sdk.NewEvent(guardianPanelOpenTopic, nil))
			bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotRequestTopic, nil))
			ui.NotifyTyped(g.summaryText(), sdk.NotifyInfo)

			return nil
		}

		switch fields[0] {
		case "profile":
			if len(fields) != 2 {
				return fmt.Errorf("usage: /guardian profile <name>")
			}

			profile := fields[1]
			previous := g.currentProfile()
			g.setProfile(profile)
			ui.SetStatus(statusKey, g.statusText())
			bus.Publish(sdk.NewEvent(sdk.GuardianProfileChangeTopic, sdk.GuardianProfileChange{
				PreviousProfile: previous,
				CurrentProfile:  profile,
			}))
			ui.NotifyTyped("Guardian profile: "+profile, sdk.NotifyInfo)

			return nil
		case "grants":
			bus.Publish(sdk.NewEvent(sdk.GuardianSnapshotRequestTopic, nil))
			ui.NotifyTyped(g.grantsText(), sdk.NotifyInfo)

			return nil
		case "clear-grants":
			bus.Publish(sdk.NewEvent(sdk.GuardianClearGrantsTopic, sdk.GuardianClearGrantsRequest{}))
			g.setGrants(nil)
			ui.NotifyTyped("Guardian grants cleared", sdk.NotifyInfo)

			return nil
		default:
			return fmt.Errorf("unknown guardian command: %s", fields[0])
		}
	}
}

func (g *TUIGuardian) handleSandboxExpansion(ui sdk.UI, bus sdk.Bus, ev sdk.Event) {
	payload, ok := ev.Payload.(sdk.SandboxExpansionRequest)
	if !ok || !isValidSandboxExpansionRequest(payload) {
		return
	}

	items := []string{
		expansionAllowOnceOption,
		expansionAllowSessionOption,
		expansionAllowProfileOption,
		expansionRunUnsandboxedOption,
		expansionDenyOption,
	}

	idx, err := ui.Select(formatSandboxExpansionTitle(payload), items, sdk.WithKeepContent())
	if err != nil {
		publishSandboxExpansionResolution(bus, payload, sdk.SandboxExpansionResolution{
			State:  sdk.SandboxExpansionDenied,
			Reason: fmt.Sprintf("%s: %v", expansionResolutionReasonDeny, err),
		})
		return
	}

	switch idx {
	case 0:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(payload.ID, expansionScopeOnce, false))
	case 1:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(payload.ID, expansionScopeSession, false))
	case 2:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(payload.ID, expansionScopeProfile, false))
	case 3:
		publishSandboxExpansionResolution(bus, payload, allowedSandboxExpansionResolution(payload.ID, expansionScopeUnsandboxedOnce, true))
	default:
		publishSandboxExpansionResolution(bus, payload, sdk.SandboxExpansionResolution{
			State:  sdk.SandboxExpansionDenied,
			Reason: expansionResolutionReasonDeny,
		})
	}
}

func (g *TUIGuardian) handleGuardianApproval(ui sdk.UI, bus sdk.Bus, ev sdk.Event) {
	payload, ok := ev.Payload.(sdk.GuardianApprovalRequest)
	if !ok || !isValidGuardianApproval(payload.Approval) {
		return
	}

	approval := payload.Approval
	items := []string{
		approvalAllowOnceOption,
		approvalAllowSessionOption,
		approvalAllowProfileOption,
		approvalDenyOption,
	}

	idx, err := ui.Select(formatGuardianApprovalTitle(approval), items, sdk.WithKeepContent())
	if err != nil {
		publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionDeny,
			Reason: fmt.Sprintf("%s: %v", approvalResolutionReasonDeny, err),
		})
		return
	}

	switch idx {
	case 0:
		publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionAllow,
			Scope:  sdk.GuardianGrantScopeOnce,
			Reason: approvalResolutionReasonAllow,
		})
	case 1:
		publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionAllow,
			Scope:  sdk.GuardianGrantScopeSession,
			Reason: approvalResolutionReasonAllow,
		})
	case 2:
		publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionAllow,
			Scope:  sdk.GuardianGrantScopeProfile,
			Reason: approvalResolutionReasonAllow,
		})
	default:
		publishGuardianApprovalResolution(bus, approval, sdk.GuardianResolution{
			Action: sdk.GuardianResolutionDeny,
			Reason: approvalResolutionReasonDeny,
		})
	}
}

func isValidGuardianApproval(approval sdk.GuardianApproval) bool {
	return approval.ID != "" && approval.DecisionID != "" && approval.Request.ID != ""
}

func isValidSandboxExpansionRequest(req sdk.SandboxExpansionRequest) bool {
	return req.ID != "" && (len(req.Filesystem) > 0 || len(req.Network) > 0 || req.Command != "")
}

func allowedSandboxExpansionResolution(requestID, scope string, unsandboxed bool) sdk.SandboxExpansionResolution {
	metadata := map[string]any{
		"request_id": requestID,
		"scope":      scope,
	}
	if unsandboxed {
		metadata["run_unsandboxed"] = true
	}

	return sdk.SandboxExpansionResolution{
		State:    sdk.SandboxExpansionAllowed,
		Reason:   expansionResolutionReasonAllow,
		Metadata: metadata,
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
	lines = append(lines, "Action: "+nonEmpty(string(req.Action), string(sdk.GuardianActionUnknown)))
	lines = append(lines, "Target: "+guardianApprovalTarget(req))

	if approval.Reason != "" {
		lines = append(lines, "Reason: "+approval.Reason)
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

func formatSandboxExpansionTitle(req sdk.SandboxExpansionRequest) string {
	lines := []string{"Sandbox: expand containment?", ""}
	lines = append(lines, "Command: "+nonEmpty(truncate(req.Command, 120), req.ID))
	lines = append(lines, "Expansion kind: "+sandboxExpansionKind(req))
	lines = append(lines, "Target: "+sandboxExpansionTarget(req))
	if req.Reason != "" {
		lines = append(lines, "Reason: "+req.Reason)
	}
	lines = append(lines, "Available scopes: once, session, profile, unsandboxed once")

	return strings.Join(lines, "\n")
}

func guardianApprovalTarget(req sdk.GuardianRequest) string {
	switch {
	case req.Command != "":
		return truncate(req.Command, 120)
	case req.ToolName != "":
		return req.ToolName
	case req.Path != "":
		return req.Path
	default:
		return req.ID
	}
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
		parts = append(parts, string(fs.Access)+":"+fs.Path)
	}
	for _, net := range req.Network {
		target := net.Host
		if len(net.Ports) > 0 {
			if target != "" {
				target += ":"
			}
			target += strings.Join(net.Ports, ",")
		}
		if target == "" {
			target = "network"
		}
		parts = append(parts, string(net.Access)+":"+target)
	}
	if len(parts) == 0 {
		return nonEmpty(truncate(req.Command, 120), req.ID)
	}
	return truncate(strings.Join(parts, "; "), 160)
}

func evidenceSummary(req sdk.GuardianRequest) string {
	if evidence := metadataValueSummary(req.Metadata["evidence"]); evidence != "" {
		return truncate(evidence, 160)
	}

	parts := make([]string, 0, 4)
	if req.ToolName != "" {
		parts = append(parts, "tool="+req.ToolName)
	}
	if req.Path != "" {
		parts = append(parts, "path="+req.Path)
	}
	if req.WorkingDir != "" {
		parts = append(parts, "cwd="+req.WorkingDir)
	}
	if req.Description != "" {
		parts = append(parts, "description="+req.Description)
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
		return v
	case fmt.Stringer:
		return v.String()
	case []string:
		return strings.Join(v, ", ")
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if part := metadataValueSummary(item); part != "" {
				parts = append(parts, part)
			}
		}
		return strings.Join(parts, ", ")
	case map[string]string:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, key+"="+v[key])
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			if part := metadataValueSummary(v[key]); part != "" {
				parts = append(parts, key+"="+part)
			}
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(v)
	}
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
	g.status.profile = profile
	g.mu.Unlock()
}

func (g *TUIGuardian) setSandbox(sandbox string) {
	if sandbox == "" {
		return
	}

	g.mu.Lock()
	g.status.sandbox = sandbox
	g.mu.Unlock()
}

func (g *TUIGuardian) setGrants(grants []sdk.GuardianGrant) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.grants = append([]sdk.GuardianGrant(nil), grants...)
}

func (g *TUIGuardian) currentProfile() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return g.status.profile
}

func (g *TUIGuardian) statusText() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return "G:" + g.status.profile + " | SB:" + g.status.sandbox
}

func (g *TUIGuardian) summaryText() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return fmt.Sprintf("Guardian %s; sandbox %s; %d session grant(s)", g.status.profile, g.status.sandbox, len(g.grants))
}

func (g *TUIGuardian) grantsText() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if len(g.grants) == 0 {
		return "Guardian grants: none"
	}

	parts := make([]string, 0, len(g.grants))
	for _, grant := range g.grants {
		label := grant.ID
		if label == "" {
			label = string(grant.Scope)
		}
		if target := guardianApprovalTarget(grant.Request); target != "" {
			label += " " + target
		}
		parts = append(parts, label)
	}

	return "Guardian grants: " + strings.Join(parts, "; ")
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
