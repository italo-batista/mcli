---
name: design-for-trust
description: Apply when designing or reviewing authentication, authorization, sessions, service-to-service identity, tokens, IAM policies, federation (OIDC, SAML, OAuth), secrets distribution and rotation, or any decision whether to trust a request.
---

# Design for Trust

Trust never comes from network location, and shared secrets give way to identity wherever identity-based authentication can replace them. Every request proves who it is, what it may do, and that both are still valid now.

**Why:** There is no inside left to defend; every request crosses a boundary, and a trust architecture is judged by how it behaves when one of its own foundations breaks.

- Deny when verification fails (IdP down, policy timeout, bad or expired token); uncertainty is never permission.
- Once several applications share users, delegate authentication to an IdP through federation; direct authentication is reasonable for a single isolated app.
- Issue identity as signed claims that receivers verify locally with the issuer's public key, without calling the IdP per request.
- Use cryptographic workload identity (mTLS, SPIFFE, OIDC federation for cloud roles) instead of shared secrets wherever it can replace them; pipeline runs exchange it for run-scoped, short-lived credentials.
- Define policy centrally and enforce it locally everywhere; a credential counts only when checked on that request.
- Applications consume trust and platforms operate it, designed for its failures: overlapping validity windows, standby CAs, fast revocation, IdP redundancy.

Source: https://design-principles.info/principles/trust/
