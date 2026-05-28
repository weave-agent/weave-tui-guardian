# tui-guardian

`tui-guardian` is the Weave TUI safety surface for Guardian approvals and sandbox expansion requests. It replaces the old sandbox cycling UI with a Guardian-first status pill, approval dialogs, slash commands, and a modal Guardian panel.

## Status

The extension adds a compact status entry:

```text
Guardian:<profile> | Sandbox:<on/off/degraded>
```

Examples:

```text
Guardian:ask | Sandbox:off
Guardian:auto | Sandbox:on
Guardian:auto + plan-mode | Sandbox:on
```

The status updates from `guardian.profile.change`, Guardian snapshots, `sandbox.status`, and sandbox registration events. When Guardian snapshots include active policy overlays, the compact status appends sanitized overlay labels after the active profile.

## Commands

- `/guardian` opens the Guardian panel and shows a summary notification, including active overlays or `overlays none`.
- `/guardian profile <name>` requests a Guardian profile change. Built-in profiles are `ask`, `auto`, and `yolo`; custom profile names from Guardian snapshots are also shown in the panel. Overlay IDs are only accepted when they are also present as real Guardian profiles.
- `/guardian grants` requests a fresh Guardian snapshot and shows cached session grants.
- `/guardian clear-grants` clears cached Guardian grants and publishes a clear-grants request.

## Keybindings

`Shift+Tab` cycles to the next known Guardian profile. The cycle order is `ask`, `auto`, `yolo`, then known custom profiles sorted by name. Custom profiles come from Guardian snapshots, profile change events, and the current profile when it is not already known. Active overlay IDs are displayed separately and are not included in the profile cycle.

## Guardian Panel

The Guardian panel opens as a blocking modal overlay and shows a flat, cursor-navigable list with:

- current Guardian profile
- current sandbox status
- active policy overlays, when present
- available profiles
- cached session grants
- recent Guardian decisions

Panel keys:

- `Up` / `Down`: move the cursor through active overlays, profiles, session grants, and recent decisions
- `Enter`: when a profile row is highlighted, publish a Guardian profile change and close the panel; overlays, grants, and decisions are informational rows
- `r`: request a fresh Guardian snapshot
- `c`: clear session grants
- `q` / `Esc`: close the panel

The footer updates with the actions available for the highlighted item.

## Dialogs

Guardian approval dialogs are opened from typed `guardian.approval.request` events and require approval, decision, and nested Guardian request IDs. Resolutions publish typed `guardian.approval.resolution` events containing the approval ID and decision ID.

Supported Guardian approval choices are:

- allow once
- allow similar for session
- add rule to profile
- deny

Selecting `add rule to profile` opens a second dialog before the allow/profile
resolution is published. The second dialog asks for the profile rule breadth and
publishes the selected `RuleScope` with the approval resolution. Depending on the
request details, it offers the narrowest applicable choices first:

- This exact file
- Files in this directory
- Files under this project
- This exact command
- Commands with this prefix
- This command family in this directory
- This network host
- Any action of this type

Sandbox expansion dialogs are opened from typed `sandbox.expansion.request` events and require a sandbox expansion request ID. Resolutions publish typed `sandbox.expansion.resolution` events and carry the request ID in `metadata.request_id`.

Supported sandbox expansion choices are:

- allow once
- allow for session
- add sandbox rule to profile
- run unsandboxed once
- deny

## Notifications

The extension shows notifications for Guardian profile changes, Guardian blocks, repeated denials, and sandbox expansion allow/deny resolutions.

## Requirements

This module targets Go 1.26.2 and uses the Weave SDK, Weave TUI APIs, Bubble Tea v2, and Ultraviolet for TUI panel rendering. It requires `github.com/weave-agent/weave` v0.0.14 or newer for Guardian policy overlays and profile rule-scope approval resolutions.
