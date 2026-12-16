---
name: design-for-high-availability
description: Apply when setting an availability target, adding redundancy, replicas or failover, choosing multi-zone or multi-region, changing a live system, adding an AI fallback, or hunting single points of failure.
---

# Design for High Availability

Expected failures and planned changes must not make a user capability unavailable beyond its defined requirement. Reason from the capability through every dependency it needs, not from component health.

**Why:** A request needs all its required dependencies at once, so their availability compounds and falls with each one added, even when each is highly available.

- Let an explicit requirement per capability decide which failures to tolerate; add a mechanism only if it removes more failure than it introduces.
- A critical external dependency is your availability ceiling unless you build an independent path around it.
- Place surviving capacity outside the failure domain you promise to tolerate, and verify its independence in practice, not just in topology.
- In a single-writer design, never let a replica decide on its own that it is the writer; multi-writer designs reconcile instead. Back up separately from replication, because corruption and deletion can reach every replica.
- Keep old and new versions working side by side during a change, and migrate data expand-then-contract so no version assumes the others already moved.
- An AI fallback counts only if it has independent capacity and preserves the capability's minimum acceptable behavior; paths sharing a provider control plane, quota pool or region are not independent.
- Availability is proven only by testing each promised failure under real load at the capability boundary, and the test ends when the system is stable again.

Source: https://design-principles.info/principles/availability/
