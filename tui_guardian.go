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

	statusKey = "guardian"

	approvalAllowOnceOption       = "Allow once"
	approvalAllowSessionOption    = "Allow similar for session"
	approvalAllowProfileOption    = "Add rule to profile"
	approvalDenyOption            = "Deny"
	approvalResolutionReasonAllow = "approved from guardian dialog"
	approvalResolutionReasonDeny  = "denied from guardian dialog"
)

type guardianStatus struct {
	profile string
	sandbox string
}

// TUIGuardian is the TUI UI surface for guardian and sandbox controls.
type TUIGuardian struct {
	mu     sync.RWMutex
	status guardianStatus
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
}

// RegisterWithBus updates cached initial state from typed guardian and sandbox
// registration/status events.
func (g *TUIGuardian) RegisterWithBus(ui sdk.UI, bus sdk.Bus) {
	bus.On(sdk.GuardianApprovalRequestTopic, func(ev sdk.Event) error {
		go g.handleGuardianApproval(ui, bus, ev)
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

func publishGuardianApprovalResolution(bus sdk.Bus, approval sdk.GuardianApproval, resolution sdk.GuardianResolution) {
	bus.Publish(sdk.NewEvent(sdk.GuardianApprovalResolutionTopic, sdk.GuardianApprovalResolution{
		ApprovalID: approval.ID,
		DecisionID: approval.DecisionID,
		Resolution: resolution,
	}))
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

func (g *TUIGuardian) statusText() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return "G:" + g.status.profile + " | SB:" + g.status.sandbox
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
