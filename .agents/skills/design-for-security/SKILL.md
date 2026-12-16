---
name: design-for-security
description: Apply when designing or reviewing data classification, network boundaries, environments, the path to production and dependency intake, production access, secrets, untrusted input, data flowing through AI models and agents, or vulnerability and incident response.
---

# Design for Security

Security emerges from how a system is designed, built, deployed and operated. Design so a breach is contained, detected and repaired while unaffected services keep running, and review complete attack paths rather than single controls.

**Why:** Every architectural decision affects what can be attacked, how far a compromise spreads and how fast the system recovers, and the weakest overlooked route defeats stronger controls elsewhere.

- Fail closed: errors, timeouts or missing config on auth or policy paths deny.
- Classify data before designing the schema; combined data takes the highest classification present.
- Systems access data, not people; human access is the exception, short-lived, scoped, approved and logged.
- Make the pipeline the only path to production for artifacts, config and feature flags. Approval at intake is not permanent, so keep correlating deployed SBOMs with new vulnerabilities.
- Treat input crossing a service or trust-zone boundary as untrusted, internal callers included.
- Enforce agent authority in tool code, not prompts, and treat retrieved content as data.
- Contain an intrusion before restoring, and restore only from verified clean sources.

Source: https://design-principles.info/principles/security/
