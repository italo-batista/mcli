---
name: design-for-performance
description: Apply when setting latency or throughput targets, optimizing a slow path, adding caching, batching or async work, tuning LLM latency or capacity, load testing, or reviewing a change on a hot path.
---

# Design for Performance

Fast enough is defined against a workload and a measurable objective. Find where time and resources actually go, remove unnecessary work, then improve the part that limits the system.

**Why:** Performance is a budget on time spread across every layer a request touches, and averages hide the tail users feel.

- State targets as a user-visible outcome, a percentile and a load condition; never set a latency target without a throughput or concurrency target.
- Fix performance before scaling; scaling should multiply good performance, not mask bad performance.
- Optimize only proven hot paths, and isolate the resulting complexity behind a clean interface.
- Load test until saturation to find the operating envelope, not merely to prove expected traffic works, and keep headroom.
- Hedge only latency-sensitive idempotent reads, and only the tail; tail latency compounds across fan-out.
- For LLMs, measure time to first token apart from generation speed, and plan capacity in tokens and concurrency, not requests per second alone.

Source: https://design-principles.info/principles/performance/
