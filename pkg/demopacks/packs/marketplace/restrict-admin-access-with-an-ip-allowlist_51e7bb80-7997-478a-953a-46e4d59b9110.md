---
id: 51e7bb80-7997-478a-953a-46e4d59b9110
status: deprecated
supersededBy: ""
date: 2026-08-05
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Restrict admin access with an IP allowlist

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The admin area was protected by an office IP allowlist before SSO with device compliance existed.

## Decision

Keep the allowlist during the SSO migration and remove it once every admin uses the identity provider with a compliant device.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| VPN-only access | Network-level control | A VPN to operate and support |

## Consequences

### Positive

- No simultaneous auth migration risk

### Negative

- Remote admins need a VPN exception
