---
id: 109fbf6e-a30b-480b-a0e7-9b89cf183576
status: accepted
supersededBy: ""
date: 2024-03-14
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use Mapperly for DTO mapping

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

`AutoMapper` configuration errors surfaced at runtime, and the reflection-based mapping showed up in startup and request profiles. A missed mapping produced a null field in a response instead of a build error.

Mapperly generates the mapping code at compile time, so **an unmapped property is a build warning** and the hot path has no reflection.

## Decision

Use [Mapperly](https://mapperly.riok.app/) source-generated mappers for DTO mapping. Keep mapping explicit and review the generated code when a mapping is non-trivial. Remove `AutoMapper` from the solution.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| AutoMapper | Flexible conventions and profiles | Runtime configuration errors and reflection cost |
| Hand-written mapping | No dependency at all | Boilerplate grows with the API surface |

## Consequences

### Positive

- Missing mappings fail the build
- Mapping cost is visible in the generated code

### Negative

- Generated files appear in diffs
- Conditional mapping needs explicit configuration

## Example

```csharp
[Mapper]
public partial class ListingMapper
{
    public partial ListingResponse ToResponse(Listing listing);
}
```

## Relations

- [Use AutoMapper for DTO mapping](use-automapper-for-dto-mapping_435ad53d-7fc1-46a0-86f4-cc3d4522ca5f.md) – Replaces the reflection-based mapper.
