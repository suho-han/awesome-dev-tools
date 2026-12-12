# context Documentation Index

Updated: 2026-12-12

Scheduled agent updates skip missing tools. See [usage.md](usage.md#2-oct-agent-update)
for interactive and unattended installation behavior.
The [local test guide](local_test.md) covers shuffled tests and the shared
Go and Swift display fixture.

This index organizes documents under `context/` by purpose. Each file owns one
role; a "Related docs" section at the end of each doc points to adjacent
material.

## User Docs — how to use `oct`

- [usage.md](usage.md): command reference for `update`, `agent-update`, `usage` (one-shot collection, env vars)
- [../docs/usage-json-schema.md](../docs/usage-json-schema.md): stable JSON output contract for `oct usage --json` (for script consumers)
- [monitoring.md](monitoring.md): always-on live view with `oct monitor` (continuous refresh, snapshots)
- [usage_alerts.md](usage_alerts.md): threshold-based OS alert configuration and behavior rules
- [icons.md](icons.md): provider icon mapping and `OCT_ICON_RENDERER` fallback notes

Role boundary: `oct usage` prints one snapshot, `oct monitor` keeps refreshing
a view, `oct usage --notify` pushes alerts when thresholds are crossed.

## Planning & Strategy — what to build next

- [roadmap_2026-09-12.md](roadmap_2026-09-12.md): canonical positioning thesis, workflow command order, phased plan (P0 positioning hygiene → P1 release gate → P2 product depth)
- [competitive_landscape_2026-09-12.md](competitive_landscape_2026-09-12.md): competitor scan + originality/open-source readiness assessment (usage space saturated; update+usage combination unoccupied)
- [opencode_quota_feature_spec.md](opencode_quota_feature_spec.md): feature spec for a planned `oct quota` command (roadmap P2)
- [todo.md](todo.md): flat backlog of future work + usage-provider endpoint research
- [usage_provider_checklist.md](usage_provider_checklist.md): pre-merge checklist for adding/changing a usage provider (each item traces to a real review finding)

Role boundary: `roadmap` decides order and priorities, `competitive_landscape`
holds the evidence behind the positioning, `quota spec` is the per-feature
design, `todo` is the unstructured backlog feeding all of them.

## Dev & Validation Docs — how to build and validate

- [local_test.md](local_test.md): local run/build/test and endpoint mocking (host-agnostic everyday workflow)
- [macbook_air_smoke_test.md](macbook_air_smoke_test.md): quick post-change smoke test on the primary macOS host (100.73.225.85)
- [platform_e2e_checklist.md](platform_e2e_checklist.md): Linux/macOS/Windows schedule & install E2E checklist (full manual matrix)
- [menubar_helper_operations.md](menubar_helper_operations.md): Swift menubar helper build/install/remote validation
- [analytics_server_operations.md](analytics_server_operations.md): production analytics collector on gcp-free-ops (oct.suhohan.kr tunnel, feedback queries, upgrades)

Role boundary: `local_test` is the everyday build/test workflow, the smoke
test is the fast host-specific sanity pass, and the E2E checklist is the full
per-platform manual matrix. The analytics operations doc owns the deployed
collector; local collector testing stays in the docs above.

## Audit Snapshots — dated, historical

Point-in-time review snapshots; their `file:line` references drift with new
commits. Do not edit them to track ongoing work — write a new dated doc
instead.

- [code_review_2026-09-10.md](code_review_2026-09-10.md): first audit pass (top-10 backlog; v0.1.5 baseline)
- [improvement_plan_2026-09-10.md](improvement_plan_2026-09-10.md): execution plan for the first pass's Top 10 (executed; still-open 4-B / 4-C release items)
- [code_review_2026-09-11.md](code_review_2026-09-11.md): second audit pass (error handling + inefficiencies); fixes landed and pushed

## Planning & Execution Archives — 2026-06 (completed)

Merged from the former `PROJECT_CONTEXT/` directory (2026-09-30). Every plan
below has been executed and the code has moved past it; each doc carries a
status banner stating what shipped and where the current doc lives. Kept as
dated records of what was decided and why — resume work from
[roadmap_2026-09-12.md](roadmap_2026-09-12.md) / [todo.md](todo.md), not from
these.

- [menubar_improvement_plan_2026-06.md](menubar_improvement_plan_2026-06.md): state-model menubar rework (executed; superseded by the Swift popover UI)
- [menubar_ux_design_2026-06.md](menubar_ux_design_2026-06.md): legacy `NSMenu` menubar UX design (superseded by the custom popover)
- [menubar_custom_ui_plan_2026-06.md](menubar_custom_ui_plan_2026-06.md): `NSStatusItem + NSPopover + SwiftUI` migration plan (executed; `macos/OctMenubar`)
- [oct_improvement_phases_2026-06.md](oct_improvement_phases_2026-06.md): release / menubar / CLI-trust hardening phases (all shipped)
- [provider_plan_detection_plan_2026-06.md](provider_plan_detection_plan_2026-06.md): `plan`/`plan_source` schema + per-provider detection (executed; `internal/usage/plan.go`)
- [remote_macos_validation_status_2026-06.md](remote_macos_validation_status_2026-06.md): remote macOS install/validation record (historical)
