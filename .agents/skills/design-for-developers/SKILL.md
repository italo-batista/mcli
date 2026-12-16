---
name: design-for-developers
description: Apply when designing or reviewing an internal developer platform, its abstractions and self-service interfaces, pre-merge validation, governance enforcement, AI on the platform, or how platform success is measured.
---

# Design for Developers

Shift down: the platform absorbs the shared operational burden and encodes the organization's standards into the default path, so teams own products without rebuilding foundations.

**Why:** Without a shared substrate teams converge on nothing, and an organization cannot govern what it cannot consistently see.

- Make secure the default, not the result of review; exceptions are explicit and controlled.
- Model what developers need, derived from how this organization actually works, not how it is built; keep that contract stable while the implementation changes.
- Ship production-grade building blocks with security, monitoring, backups and resilience built in, never a bare primitive.
- Prefer logical boundaries (namespaces, labels, policies, roles) over physical ones (accounts, VPCs, clusters).
- Earn voluntary adoption before any mandate, and drop any metric that cannot change the roadmap.
- Turn organizational practices into explicit, enforceable platform capabilities; without them AI remains an assistant waiting for humans.

Source: https://design-principles.info/principles/platform/
