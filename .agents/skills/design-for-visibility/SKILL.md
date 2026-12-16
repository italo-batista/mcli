---
name: design-for-visibility
description: Apply when adding logs, metrics, traces or events, designing error responses, adding real-user or synthetic monitoring, defining SLOs, dashboards or alerts, choosing sampling and retention, or building telemetry platforms and AI-assisted investigation.
---

# Design for Visibility

Design the system to produce the evidence that explains what happened, where and why, before an incident needs it. Start from the questions an incident will ask, then choose what to collect.

**Why:** Modern systems hide causality; a visible failure may be only the final symptom of a chain across services, queues and dependencies.

- Make every measurement sliceable by high-cardinality dimensions (version, region, endpoint, flag, deploy), and record every change as a structured event.
- Measure what users actually experience with real-user and synthetic monitoring; when metrics and reality diverge, trust reality.
- Return a trace ID with every error, and group errors by cause, not message.
- Page on sustained user impact against SLOs using burn rate, or immediately when users, revenue, data or security are at risk, not on individual failures or per-component metrics; anything informational is not an alert.
- Keep complete traces on errors and richer capture on slow paths, thin routine traffic, and keep secrets and personal data out of telemetry unless explicitly protected.
- AI amplifies observability, it cannot replace it; engineers validate the conclusions it drafts.

Source: https://design-principles.info/principles/visibility/
