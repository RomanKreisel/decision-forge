---
id: 462501a5-90d0-4f50-9c21-e1add697cfd4
status: accepted
supersededBy: ""
date: 2025-11-17
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Keep card data out of scope with hosted fields

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Storing card numbers would put the marketplace in the highest `PCI` scope and require a much larger security program.

## Decision

Collect card details in provider-hosted fields and keep only a provider token. **The marketplace never sees or stores a PAN or CVV**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A redirect checkout | Smallest PCI scope | Buyers leave the marketplace domain |
| A native SDK with encrypted fields | Better mobile experience | More client integration work |

## Consequences

### Positive

- PCI scope stays at the lowest level
- Provider handles 3-D Secure flows

### Negative

- Checkout styling and behavior depend on provider widgets
