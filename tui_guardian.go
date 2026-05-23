package tuiguardian

import (
	"context"
	"sync"
	"time"

	"github.com/weave-agent/weave/sdk"
)

const (
	extensionName = "tui-guardian"

	defaultGuardianProfile = "ask"
	defaultSandboxState    = "off"

	statusKey = "guardian"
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
