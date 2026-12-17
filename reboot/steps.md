# Reboot-Schritte (Checkliste)

> Status: **beschlossen** — alle aufgeführten Schritte sind im Scope (Auswahl vom 2026-10-28).
> Begleitdokument: `reboot/thoughts.md`.
>
> **Gegenüber dem Erstentwurf entfernt:** 3 und 4 (Spikes), 27 und 28 (Pilot/Retrospektive).
>
> **Neuausrichtung 2026-10-30:** Der Bestand wird nicht neu gebaut, sondern auf die
> Reboot-Architektur umgearbeitet; Multi-Org entfällt (Türen bleiben offen), KI/LLM wird
> Entwicklungsschwerpunkt (PoC `C:\source\adr-markdown-poc` als Referenz). Maßgeblich für
> die Umsetzung ist jetzt [`realignment.md`](realignment.md) — RD-1…RD-3, Entscheidungen
> S-1…S-6, vertagte KI-Entscheidungen D-A1…D-A4, Slice-Roadmap in §8.

## Legende

- `[ ]` offen · `[x]` erledigt
- Jeder Schritt verlinkt auf sein Ergebnisdokument unter `reboot/results/`. Die Dateien entstehen beim Bearbeiten des jeweiligen Schritts; bis dahin ist der Link als *(folgt)* markiert.

---

## Phase 0 — Herausfordern & absichern

- [x] **1 — Pre-mortem-Workshop**
  „Es ist in sechs Monaten. DecisionForge ist gescheitert. Sag mir, warum.“ → Failure Modes, Ursachen, Gegenmaßnahmen, Kill-Kriterien, Frühwarnsignale.
  Ergebnis: [`01-pre-mortem.md`](results/01-pre-mortem.md) — 10 Failure Modes, Second-System-Analyse, Wirkungs-Loops, 9 Kill-Kriterien, 12 Frühwarnsignale, 10 Plan-Amendments (2026-10-28; Schwellenwerte noch zu bestätigen)

- [x] **2 — v1-Scope, Erfolgskriterien und Non-Goals**
  Ein Projekt, CLI + lokaler Service + SPA, KI mit Tools, RAG, `adr://`-Links, Attachments. Bewusst vertagt: Multi-Org, Benutzerverwaltung/OIDC, deployed Backend, DB/Sync, Approvals, Provider-Pluralität.
  Ergebnis: [`02-scope.md`](results/02-scope.md) — Core/Gated/Out-Split (AI und RAG gegated), 10 Kern-Capabilities, Outcome-Metriken aus dem Pre-mortem, 13 Non-Goals mit Revisit-Trigger, Meilensteine M0–M6 (2026-10-29; Gating, Backlinks und Windows-Support zu bestätigen)

- [x] **5 — Restliche offene Punkte schließen**
  AI-Provider, Editor-Library, RAG-Details, Attachment-Limits, API-Key-Ablage, Streaming vs. Polling.
  Ergebnis: [`05-open-decisions.md`](results/05-open-decisions.md) — eigener Agent-Loop + OpenAI-kompatibler Client (Default OpenRouter), Markdown-Quelle + Live-Preview ohne WYSIWYG, RAG-Details (Section-Chunks, Cache, Gate), Attachment-Limits, OS-Keychain via go-keyring, SSE mit Proposal/Confirm (2026-10-29)

---

## Phase 1 — Entscheidungen formalisieren

- [x] **6 — Neuen ADR-Corpus ab 0 aufsetzen**
  Neue Reihe ab 0; Ideen aus alten ADRs übernehmen, aber keine vollständigen ADRs; neu schreiben (Englisch).
  Ergebnis: [`06-adr-corpus.md`](results/06-adr-corpus.md) — 18 neue ADRs (N-01–N-18) im neuen Schema, frische UUIDs ohne Nummernpräfix; Struktur, Local-first, Storage, CLI/API, ETag, `adr://`, Attachments, lokaler Zugriff, AI (Gate/Loop/Confirm/SSE), Editor, RAG, Keychain, i18n; Mapping Alt→Neu für Schritt 7 (2026-10-29)

- [ ] **7 — Bestehenden ADR-Corpus bereinigen**
  Obsolete ADRs superseded markieren (Multi-Org, Modi/Sync, Backend, DB, Auth, alter CLI-Scope, alte LLM-Integration), Relations aktualisieren, Historie erhalten.
  → 2026-10-30: wird **im Slice „Schema & Corpus“** zusammen mit der Schema-Migration umgesetzt (siehe unten); kein separates Ergebnisdokument mehr.

- [ ] **8 — ADR-Review-Pass**
  Widersprüche prüfen: plain Markdown vs. `adr://`-Kanonik, Title/H1 vs. Slug, `supersededBy`, Attachment-Besitz, ein Provider vs. Seam.
  → 2026-10-30: entfällt als separater Schritt; die Checks sind Abschluss des Slices „Schema & Corpus“ (Checkliste steht in [`results/06-adr-corpus.md`](results/06-adr-corpus.md) §8).

- ~~**9 — Leichter ADR-Workflow**~~
  → 2026-10-30: entfällt als eigenes Dokument. Arbeitsregel bis zum ersten Release: in-place ändern, solange kein Code regiert; danach superseden (in `realignment.md` §7 festgehalten). Invarianten stehen in N-01.

---

## Umsetzung — Slices (ab 2026-10-30)

Ersetzt die bisherigen Phasen 2–4 (Schritte 10–26), weil das bestehende Projekt umgearbeitet wird statt neu gebaut (RD-1, `realignment.md` §1). Eigenständige Architektur-/API-/UX-/NFR-/Test-Dokumente (Schritte 10–15) entfallen — deren Inhalte entstehen just-in-time in den Slice-Plänen unter `plans/` (alte Schrittnummern in Klammern). Dogfooding (Schritt 26) beginnt mit Slice 1 und läuft kontinuierlich (Friction-Log); K-1 (Walking Skeleton) ist vom Bestand bereits erfüllt.

- [ ] **Slice 1 — Schema & Corpus** (Schritte 7+8; Lint-Regeln aus 12)
  Migration auf das N-01-Schema (Code in `pkg/adr`, SPA-Formular, alle 49 ADR-Dateien), obsolete ADRs superseden, vier behaltene migrieren, ADR-Anpassungen N-03/N-05/N-15/N-16, README-Neufassung, Housekeeping.
  Plan: [`plans/20261030-schema-and-corpus-alignment.md`](../plans/20261030-schema-and-corpus-alignment.md) *(folgt)*
- [ ] **Slice 2 — Single-Project & API** (Schritte 11+19; Org-Entfernung)
  Org-Layer entfernen (Config, `pkg/organization`, `/orgs/`-Pfade, SPA), ein OpenAPI-Spec unter `/api` (N-06), Config auf Single-Project, hey-api-Regen, Capabilities-Entscheidung.
- [ ] **Slice 3 — KI-Assistent** (Schritt 22; AI-Teile aus 14+15)
  Entscheidungspaket D-A1/D-A2/D-A3 am Plananfang (`realignment.md` §6); Client/Loop/Corpus-Tools nach PoC-Vorbild; Chat-UI mit Tool-Karten; `apiKeyRef` (env zuerst, Keychain im Slice); schlanke Golden-Task-Liste.
- [ ] **Slice 4 — Editor & Attachments** (Schritt 21 + Attachment-Teile aus 11/19)
  Toast UI ersetzen (Body als Quelle + Live-Preview, Frontmatter-Formular bleibt), `markdown-it`+DOMPurify, Attachments nach N-09/D4.
- [ ] **Slice 5 — Suche & RAG** (Schritt 23)
  Keyword-Baseline zuerst; Embeddings + In-Memory-Index + Cache; gegated über K-5.
- [ ] **Slice 6 — Zugriffsschutz & Hardening** (Schritte 14+24)
  Fragment-Key + Token (N-10), Host/Origin-Checks, Bedrohungsmodell-Tests (K-7), Fehler-/Empty-States, a11y.
- [ ] **Slice 7 — Release** (Schritt 25)
  Release-Artefakte (lokal cross-built) + Smoke-Test (K-9), Beispielprojekt, Install-/Upgrade-Doku, Release-Checkliste; CI/CD vertagt (2026-10-30: lokale Builds, kein spezielles Werkzeug).
