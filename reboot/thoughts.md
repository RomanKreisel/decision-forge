# Reboot-Gedanken (Rohfassung)

> Status: Arbeitstandokument des Reboot-Prozesses — bewusst provisorisch und unsortiert.
> Name des Projekts bleibt unverändert: **DecisionForge**.
>
> Aktualisiert nach dem Abfrage-Interview (2026-10-28) — Ergebnisse in Abschnitt 7 „Erste Beschlüsse“.

## 1. Warum Reboot?

Der Fokus der bisherigen Arbeit wurde falsch gesetzt. Der Architekturhorizont war viel zu breit:

- ADRs auf verschiedenen Ebenen (Organisationen, Hierarchien, vererbbarer Kontext)
- Multi-Betriebsmodi (Standalone / Synced / Cloud) mit Sync-Architektur
- Deployed Backend (Serverless), Datenbank (bbolt), DB-Abstraktionsschicht
- Authentifizierung (OIDC/BFF, API-Tokens)
- Web-UI als „zweites Zuhause“ (Edit-Surface, Validation, Approvals …)
- Von Anfang an Provider-flexibler Aufbau überall

Das Ergebnis: Viel Config-Plumbing und API-Oberfläche für Zukunftsfeatures, die noch niemand benutzt — und der eigentliche Kern (am ADR arbeiten, mit KI-Unterstützung) kam kaum voran.

## 2. Neuer Fokus

### 2.1 Single-Solution für ein einzelnes Projekt

- Genau **ein** DecisionForge-Projekt pro Setup. Keine Organisationshierarchie, keine Multi-Org-Verwaltung im Kern.
- Aber so gebaut, dass Multi-Org später nachgerüstet werden könnte (nichts „zumauern“).

### 2.2 CLI als Zentrale — mit lokalem Webservice

- CLI, lokaler Webservice und Web-Oberfläche konzeptionell **alle bleiben im Produkt**.
- **Neue Gewichtung:** Die CLI wird primär darauf fokussiert, **den Webservice anzubieten** — der lokale Service ist die Zentralschnittstelle des Reboots (für SPA, AI-Tools und externe Clients).
- Kein deployed Backend, kein Sync, kein Betrieb in der Cloud für Tag 1.

### 2.3 Lean Architecture

- **Filesystem-Storage zuerst.** ADRs sind Markdown-Dateien mit YAML-Frontmatter im Repository. Git (oder was auch immer der Nutzer vorgesehen hat) ist die Versionsgeschichte.
- Kein DB-Repository, keine Repo-Abstraktionsschicht „für später“, keine bbolt/pgvector-Planungen im initialen Umfang.
- Aufsplitten in eigenes Repo oder andere Storage-Backends: später entscheiden, wenn überhaupt.
- **ADRs sollen grundsätzlich simple, plain Markdown bleiben.**

### 2.4 AI zuerst — das eigentliche Kernfeature

- **LLM mit Tools** zur ADR-Erstellung und -Überarbeitung. Beispiel-Tools: Markdown-Dateien lesen/schreiben, Frontmatter validieren, Links auflösen, Corpus durchsuchen. Das LLM soll *arbeiten*, nicht nur Textbausteine liefern.
- **RAG für die Suche** über den bestehenden ADR-Corpus (Embeddings + semantische Suche, initial in-memory).
- **Genau ein AI-Provider** zu Beginn („irgendwas günstiges als Service“). Schnittstelle ganz schmal halten; weitere Provider erst bei Bedarf.

### 2.5 Architekturprinzip — schlank, klar, nicht over-engineered

- **Schlank statt vollständig:** Wir bauen eine bewusst einfache Architektur — sauber strukturiert, aber ohne Vorgriff auf hypothetische Zukünfte. Abstraktionen, Schichten und Verallgemeinerungen entstehen nur, wenn ein **aktueller** Bedarf sie rechtfertigt (kein „für später“-Design).
- **Klare Verantwortlichkeiten:** Best Practices gelten. Jeder Code-Bestandteil hat eine klar definierte Aufgabe; jedes Artefakt (Paket, Datei, Typ, Endpoint) muss einen erkennbaren Zweck haben. Keine Sammelpakete, keine toten oder spekulativen Codepfade.
- **Refactorings sind eingeplant:** Wir akzeptieren bewusst, dass Strukturen später umgebaut werden müssen. Ein Refactoring ist kein Eingeständnis eines Fehlers, sondern das bevorzugte Mittel, wenn es **Komplexität reduziert**. Dauerhafte Komplexität wiegt schwerer als die einmaligen Kosten eines Refactorings.
- **Nahtstellen (Seams) statt Vorrats-Abstraktionen (YAGNI):** Wir bauen keine Flexibilität auf Vorrat — **YAGNI** („You Aren't Gonna Need It“). Wo eine Grenze aber **heute** schon einen konkreten Nutzen hat — etwa eine schmale Schnittstelle, die den Code testbar macht oder I/O kapselt — ziehen wir bewusst eine kleine Naht (Seam). Eine Naht muss sich heute rechtfertigen (Testbarkeit, ein bekannter zweiter Nutznießer, klarere Struktur). Eine vollständige Abstraktionsschicht mit nur einer Implementierung und ohne konkreten Bedarf ist over-engineering und unterbleibt.
- **Lean ist nicht schludrig:** Tests, Lint, Fehlerbehandlung und Datenintegrität (z. B. ETag/If-Match) bleiben selbstverständlich — schlank bezieht sich auf **Struktur und Umfang**, nicht auf Sorgfalt.
- **Entscheidungsregel:** Bei zwei vertretbaren Lösungen gewinnt die **einfachere**, solange sie die Anforderungen klar erfüllt. Komplexität muss begründet werden — nicht Einfachheit.

## 3. Links & Attachments (drängendes Detail)

Links zu anderen ADRs und Attachments (z. B. Bilder im Markdown) sind wichtig und ungelöst, weil dieselben Dateien in drei Kontexten laufen:

1. **Filesystem** (Nutzer-Editor + CLI): relative Pfade
2. **API-Auslieferung** (SPA oder Tools holen sich die Dateien): „unabhängige“ Adressierung
3. **Links im Browser** (SPA/Viewer öffnet Ziele)

### Link-Protokoll (entschieden)

- **Präfix: `adr://`** mit **UUID im Pfad**:

  ```
  adr://<uuid>/<kebab-title>.md
  ```

- Attachments analog: `adr://attachment/<name>_<uuid>.<ext>` — die UUID ist die **des referenzierenden ADR** (Option B, entschieden).

- Die UUID ist der stabile Schlüssel (der Kebab-Title im Pfad ist kosmetisch/human-friendly und kann sich ändern, ohne den Link zu brechen).
- **Kanonische Formen je Kontext (bewusste Dreiteilung):**
  - **Dateisystem:** relative Pfade — ADRs bleiben plain, Git-freundliches Markdown
  - **API (Service):** `adr://<uuid>/<kebab-title>.md` als kontextfreie kanonische Referenz; Regex-Konvertierung beim Ein-/Auslesen
  - **SPA:** interne SPA-Links (Router-Links), aus `adr://`-Referenzen generiert
- Konversion per einfachem Regex in beide Richtungen.
- **Attachments & Bilder — gelöst (Details Abschnitt 7.13):** Dateisystem `attachments/<name>_<ADR-uuid>.ext` mit relativen Links; kanonisch in der API `adr://attachment/<name>_<ADR-uuid>.<ext>`; SPA lädt Bytes auth-agnostisch per Service-Fetch und rendert sie als Object-URLs (Uploads erscheinen sofort als Object-URL, im Markdown steht die kanonische Referenz).
- Weitere offene Punkte: `supersededBy` (jetzt `adr://`) in den Link-Flow eingebettet; Backlinks / „referenziert von“-Auflistung.

## 4. Bestandsaufnahme: Was der bestehende Code heute macht (Stand vor Reboot)

Kurzfassung der Code-Realität (Quellen: `pkg/`, `apps/cli/`, `apps/web-ui/`, README + docs/adr):

**Existiert und funktioniert:**
- `dfcli`: `init`, `adr create` (Template + UUID + Editor), `adr edit`, `adr list`, `adr lint`, `web` (Lokalserver 127.0.0.1:4300 + Browser-Autostart)
- Filesystem-Repository `pkg/adr/fs_adr_repository.go`: `<slug>_<uuid>.md`-Naming mit Regex, YAML-Frontmatter (`id/title/status/date/supersededBy/participants/notes`), atomare Writes, ETag = SHA-256, Optimistic Locking (If-Match), Rename-Flow mit Reference-Rewrite bei Title-Änderung
- Lint/Validate: Frontmatter-Schema + Corpus-Regeln (duplicate ids, `supersededBy`-Ziele, relative Body-Links, Filename-Konsistenz)
- Lokale REST-API über huma/v2, date-versioniert (`/api/20260730/...`), OpenAPI-Codegen → hey-api TS-Client; Swagger UI unter `/docs`
- Angular-SPA (Signals, Material, Transloco, Toast UI Editor), über `go:embed` im dfcli-Binary ausgeliefert; ADR-Formular + Live-Validation, Link-Picker-Toolbar-Button
- Multi-Org-Konfiguration in `.decision-forge/config.yml` + `organization-config.yml` (`name`, `mode`, `templates[]`, `ai.enabled`)
- `mode: standalone|synced|cloud` nur als Config-Wert + Cloud-Mode-Gating („CLI darf im Cloud-Mode nicht schreiben“)

**Existiert nicht (Doku-only, oder Config-Slot ohne Substanz):**
- Kein DB/bbolt, keine DB-Abstraktion, kein Sync
- Kein LLM/Embedding/RAG-Code — `ai.enabled` ist nur ein Config-Feld + Capabilities-Flag, das niemand konsumiert
- Kein Auth, kein OIDC/BFF (nur „localhost = no auth“)
- Attachment-Handling nicht implementiert (nur Konventions-Doku)
- Kein Link-Protokoll, keine Backlinks, keine Link-UUID-Auflösung

## 5. Entscheidungsliste (Behalten / Überarbeiten / Zurückstellen)

Endstatus aus dem Abfrage-Interview:

| # | Entscheidung (beobachtet, im Code oder ADR) | Status zum Reboot |
|---|---|---|
| 1 | Go für CLI (+ Bibliothekscode) | **Behalten** — aber Code nicht übernehmen, nur Ideen |
| 2 | Filesystem-Storage, `<slug>_<uuid>.md`, Frontmatter-Schema | **Überarbeiten** — Naming bleibt; Title wandert in den Body (eine einzeilige H1), `supersededBy` auf `adr://` |
| 3 | CLI-Scope: init/create/edit/list/lint + `web` | **Überarbeiten** — minimal Tag 1: `init`/`serve`/`list`/`lint`; Create/Edit via SPA (API) |
| 4 | Lokale REST-API (huma, date-versioniert, OpenAPI-Codegen) | **Überarbeiten** — ein OpenAPI-Spec + hey-api Codegen, ohne date-versionierte Pfade |
| 5 | Angular-SPA + embed im Binary | **Behalten konzeptionell**, aber **nur Ideen portieren** — kein Code-Carryover |
| 6 | Multi-Org-Konfigurationsmodell | **Überarbeiten** — auf Single-Project kürzen, nichts verbauen (Nachrüstung möglich) |
| 7 | Betriebsmodi standalone/synced/cloud | **Zurückstellen** (Plumbing ohne Substanz; kein Verbau der Nachrüstbarkeit) |
| 8 | ETag/Optimistic Locking | **Behalten** — Konfliktschutz wird gebraucht, sobald AI/Tools über die API schreiben (SHA-256, If-Match, 412-Flow) |
| 9 | Auth: OIDC/BFF/API-Token | **Überarbeiten** — kein volles Auth-System, aber lokaler Token-Schutz (Key im URL-Fragment → kurzlebiges Token/JWT), siehe 7.15 |
| 10 | DB/bbolt + DB-Abstraktion | **Zurückstellen** |
| 11 | Sync-Engine/Deployed Backend/Serverless | **Zurückstellen** |
| 12 | AI: `ai.enabled`-Slot, LLM-ADR-Doku | **Überarbeiten** — AI wird Kernfeature (LLM + Tools, RAG in-memory, OpenAI-kompatibel, genau ein Provider) |
| 13 | Links: `supersededBy` (Filename-Form), relative Body-Links, Rename-Rewrite, Link-Picker | **Überarbeiten** — `supersededBy` auf `adr://` umgestellt; Integration in den Link-Flow |
| 14 | Attachments-Konvention (Doku-only) | **Überarbeiten** — Dateisystem `attachments/<name>_<uuid>.ext`; API kanonisch `adr://attachment/...`; SPA-Auslieferung via Service-Fetch (Variante 2) |
| 15 | Frontend-ADR-Details (hey-api codegen, Transloco, Toast UI …) | **Überarbeiten** — hey-api Codegen bleibt (ein Spec), Transloco bleibt (SPA mehrsprachig), Rest nur Ideen-Portierung |

## 6. Bestehende ADRs (docs/adr/*)

- Beim Reboot **erstmal nichts anfassen**. Reboot erfasst zuerst nur Gedanken (dieses Dokument).
- ADR-Revisionen (insb. Supersede-Markierungen für Multi-Org/Modi/Backend/DB/Auth/Sync) folgen in einem späteren Schritt.

## 7. Erste Beschlüsse (Abfrage-Interview, 2026-10-28)

### 7.1 Go — behalten, Code aber nicht übernehmen

- **Go bleibt die Sprache.**
- **Aber:** Bestehender Code wird tendenziell **nicht** übernommen — „nur Ideen“. Der Reboot baut frisch auf; der existierende Code (`pkg/`, `apps/cli/`, `apps/web-ui/`) dient als Referenz und Ideenlieferant, nicht als Basis.

### 7.2 CLI + Webservice — „grundsätzlich behalten wir alles“

- CLI, lokaler Webservice und Web-Oberfläche konzeptionell **alle bleiben im Produkt**.
- **Neue Gewichtung:** Der Fokus der CLI liegt darauf, **den Webservice anzubieten** — der lokale Service ist damit die Zentralschnittstelle des Reboots.
- *Auslegungsannahme (beim nächsten Review bestätigen):* Die SPA wird nicht samt Code übernommen, sondern auf Basis der Ideen neu und schlank gebaut (siehe 7.3).

### 7.3 SPA-Arbeit — nur Ideen portieren

- Bisheriger Angular-Code (Formular, Live-Validation, Link-Picker, Toast-UI-Integration, Lint-Findings-Layout) wird **nicht 1:1 übernommen**.
- **Nur die Ideen/Konzepte** gehen in den Reboot ein; die neue SPA wird deutlich kleiner gestaltet — abgestimmt auf den AI-Flow statt einer Vollwert-Werkstatt.

### 7.4 Multi-Org & Modi — Single-Project, nichts verbauen

- Initial reicht **Single-Project/Single-Org**.
- **Aber:** So gestalten, dass **Multi-Org später nachgerüstet** werden kann — Datei-Layout, Config-Struktur und Service-API nicht „zumauern“.
- Modi (standalone/synced/cloud) und Sync: zurückgestellt (kein aktiver Code mehr im Reboot-Scope).

### 7.5 Frontmatter-Schema — überarbeitet: Title in den Body

- **Title wandert aus dem Frontmatter in das Markdown selbst:** eine **einzeilige Level-1-Headline** am Anfang des Bodies.
  - Lint erzwingt **genau eine H1** (einzeilig — keine mehrzeiligen Titelblöcke, wie bisher auch nicht anders).
  - API und SPA lesen den Titel aus dem Body aus.
- Frontmatter ab Reboot: `id`, `status`, `supersededBy`, `date`, `participants[]{name,email,stance}`, `notes` (kein `title`-Feld mehr).
- Unverändert bleiben: Status-Enum `proposed | accepted | deprecated | superseded | rejected` und die Status-Kohärenz-Regeln (z. B. `supersededBy` ⇔ `status=superseded`).
- Mitdenken: Konsistenz zwischen Body-H1, Dateinamen (Kebab-Slug) und der bisherigen lint-Regel `filenameTitleMismatch` neu entwerfen.

### 7.6 Dateinamen — behalten

- Konvention bleibt `<kebab-title>_<uuid-v4>.md`.
- Slug (Lesbarkeit) + UUID (stabile, mechanische Referenz).

### 7.7 Link-Protokoll — `adr://` mit UUID im Pfad

- **Präfix: `adr://`**, Format: **`adr://<uuid>/<kebab-title>.md`**.
- Kanonische Formen je Kontext: relative Pfade im Dateisystem, `adr://` in der API, SPA-interne Links in der SPA (Details in Abschnitt 3).
- **`supersededBy` wechselt auf `adr://`-Form überall** (Abschied von der bisherigen Filename-Form — Entscheidung aus der Interview-Durchsicht): Frontmatter-Feld und alle programmatischen Referenzen benutzen dieselbe `adr://`-Referenzform; Resolution/Existenz-Checks im Lint entsprechend anpassen.
- **Attachments — Dateisystem fest:** `attachments/<name>_<ADR-uuid>.ext` als relative Links im Markdown (sonst funktioniert die lokale Vorschau/Editor-Ansicht nicht). Kanonische Form in der API: **`adr://attachment/<name>_<ADR-uuid>.<ext>`**.
- **Attachments — Auslieferung entschieden: Variante 2 (Service-Fetch → Blob/Object-URL).** Details und Editor-Feasibility in Abschnitt 7.13.
- **Attachments — UUID-Träger entschieden (Option B): die UUID des referenzierenden ADR.** Damit entspricht die Konvention der bestehenden `adr-structure-definition` („attachment UUID must match the id of the referencing ADR“). Konsequenzen (API-Lookup, Eindeutigkeit, Aufräumen, Lint) in Abschnitt 7.13.

### 7.8 AI-Provider — bewusst vertagt (Später entscheiden)

- Entscheidung wird absichtlich **vertagt**; beide Varianten bleiben als dokumentierte Alternativen:
  - **OpenRouter** — OpenAI-kompatibel, viele günstige Modelle, ein API-Key; DecisionForge baut einen eigenen kleinen Agent-Loop (LLM + Tools).
  - **OpenCode als AI-Schicht** — OpenCode selbst nutzen statt eines eigenen LLM-Clients; architektonisch ein anderer Weg (Agent-/Tool-Loop läge außerhalb von DecisionForge, die CLI/Service liefern nur Tools).
- Vor der Wahl: Konkretes Tool-Set und die Konsequenzen für die Agent-Architektur dokumentieren und beide Varianten daran bewerten.
- **Unstrittig:** Erstmal genau **ein** Provider; Schnittstelle so schmal halten, dass Nachrüsten möglich ist.

### 7.9 AI-Abstraktion & RAG — OpenAI-kompatibel + in-memory

- Provider-Client: **OpenAI-kompatible REST-API**, konfigurierbar via `baseUrl` / `apiKey` / `model` (dünne Abstraktion).
- **RAG initial: in-memory** — Embeddings über dieselbe API, Ähnlichkeitssuche in-memory (cosine), Index beim Start/Index-Refresh gebaut. Keine persistente Vector-DB, kein sqlite-vec (später möglich).

### 7.10 LLM-Workflow — LLM schreibt Dateien

- **Agentischer Flow:** Das LLM bekommt Tools (Dateien lesen/schreiben/editieren, ADRs validieren/linten, Corpus durchsuchen) und **bearbeitet die ADR-Markdowns direkt**.
- Absicherung: Nutzer-Bestätigung bei Schritten bzw. Diff-Ansicht vor dem Commit (Details offen).

### 7.11 Bestehende ADR-Doku — erst später

- Die ADR-Dateien unter `docs/adr/` werden beim Reboot **erstmal nicht angefasst**; ADR-Revisions/Supersede-Markierungen folgen später.

### 7.12 Sprach-Konvention (Neu)

- **Unterlagen:** `reboot/thoughts.md` **und** `reboot/steps.md` dürfen auf **Deutsch** bleiben; **alle anderen** Reboot-/Projekt-Unterlagen (ADRs, Pläne, README, Code-Kommentare, Docs) sind auf **Englisch** zu verfassen.
- **Im Produkt:**
  - **CLI:** Ausgaben, Meldungen, Help-Texte — **nur Englisch** (keine i18n nötig).
  - **SPA:** **mehrsprachig** von Anfang an via **Transloco** (begonnen wurde de/en); Mehrsprachigkeit ist Teil des SPA-Konzepts, kein späteres Anhängsel.

### 7.13 Attachments: Auslieferung, Namensschema & Editor-Feasibility (F2, entschieden)

**Namensschema & API (Option B — ADR-UUID):**

- Datei: `attachments/<name>_<ADR-uuid>.<ext>`; `<name>` muss **innerhalb desselben ADR eindeutig** sein (mehrere Anhänge pro ADR teilen sich die UUID).
- Kanonische Referenz bleibt `adr://attachment/<name>_<ADR-uuid>.<ext>`; die Auflösung ist **zusammengesetzt** (UUID + Name) — bewusst akzeptiert.
- API: `POST /api/adrs/{adrUuid}/attachments` (multipart, liefert Dateiname + kanonische Referenz), `GET /api/adrs/{adrUuid}/attachments/{filename}` (Bytes), `GET /api/adrs/{adrUuid}/attachments` (Liste). Uploads aus der SPA und aus LLM-Tools benutzen denselben Pfad.
- **Vorteile, die wir damit einkaufen:** Per-ADR-Auflistung und deterministisches Aufräumen (beim Löschen des ADR dessen Anhänge mitlöschen/verschieben), klare Besitzverhältnisse, Konvention deckt sich mit der bestehenden `adr-structure-definition`.
- **Cross-ADR-Referenzen:** Eine Datei darf aus anderen ADRs verlinkt werden; Eigentümer bleibt der ADR in der UUID. Lint kann das optional als Info ausweisen.
- **Cache-Key:** `(ADR-UUID, Dateiname)` bzw. die kanonische Referenz — Object-URL-Map entsprechend.

**Auslieferung — Variante 2 (auth-agnostischer Service-Fetch):**

- Die SPA rendert Attachment-Referenzen **nicht** als direkte API-URL. Stattdessen: `AttachmentService` holt die Bytes (mit vorhandener Auth-Mechanik, egal ob Cookie oder Bearer) → `Blob` → `ObjectURL` → an das Markdown-Rendering übergeben.
- **Upload-Flow:** Beim Einfügen (Paste/Drag&Drop) wird sofort eine **Object-URL im Speicher** erzeugt (Vorschau funktioniert ohne Wartezeit). Parallel wird die Datei über den ADR-Attachment-Endpoint persistiert (die ADR-UUID ist im Bearbeitungskontext bekannt); im Markdown landet **die kanonische Referenz** (`adr://attachment/<name>_<ADR-uuid>.<ext>`), **niemals eine `blob:`-URL`. Die Object-URL lebt nur im Auflösungs-Cache des Renderers (Map: kanonische Referenz → Object-URL), bis der Service sie ersetzen kann.
- Varianten 1 (direkte Img-URLs), 3 (Capability-URLs ohne Auth) und 4 (Data-URL-Inlining) sind **verworfen**.

**Editor-Feasibility (geprüft am installierten `@toast-ui/editor` 3.2.2):**

- `hooks.addImageBlobHook(blob, callback)` existiert und feuert bei Paste/Drag&Drop von Bildern — taugt für den Upload-Flow (Callback fügt die Markdown-Referenz ein).
- `customHTMLRenderer` existiert auf `Editor` **und** `Viewer`; `image`- und `link`-Nodes liefern `destination` — d. h. die Umschreibung `adr://attachment/...` → Object-URL beim Rendern ist sauber möglich.
- **Befund 1 — WYSIWYG-Lücke:** `customHTMLRenderer` wirkt nur auf den Markdown-Preview-/Viewer-Pfad, **nicht auf den WYSIWYG-Modus** (ProseMirror-Rendering). Im WYSIWYG würden `adr://`-Bilder nicht aufgelöst. Mitigation: Editor fest im **Markdown-Modus** betreiben (`initialEditType: 'markdown'`, `hideModeSwitch: true`) — passt ohnehin zur „plain Markdown“-Philosophie.
- **Befund 2 — Sanitizer blockiert `blob:`:** Toast UI bündelt DOMPurify 2.3.3 mit Default-`ALLOWED_URI_REGEXP` (nur http/https/mailto/tel/… — `blob:` fällt raus). Die per Renderer erzeugten Object-URLs würden **wegdesinfiziert**. Mitigation: `customHTMLSanitizer` bereitstellen, das `blob:` (und ggf. `data:` für kleine Bilder) explizit erlaubt.
- **Befund 3 — Projekt archiviert:** Das `nhn/tui.editor`-Repo wurde am **2. September 2026 archiviert** (read-only). Für den Reboot-Neubau daher **nicht als Abhängigkeit übernehmen** — die Feasibility-Erkenntnisse gelten aber für jeden Markdown-Renderer (URL-Rewrite ist renderer-agnostisch; nur der Paste/Drop-Upload-Hook ist editor-spezifisch und leicht selbst nachzubauen).
- **Entscheidung — Editor-/Renderer-Auswahl bewusst offen (bis zur Implementierung):** Welche Markdown-Editor-Library zum Einsatz kommt, wird erst beim Implementieren entschieden. Für die Ausschreibung/Evaluierung sind die Anforderungen festgehalten:
  - Custom-Renderer für `image`/`link` (URL-Rewrite `adr://` → Object-URL)
  - Upload-Hook für Paste/Drop (Object-URL sofort, kanonische Referenz im Markdown)
  - Sanitizer, der `blob:` (und ggf. `data:`) zulässt bzw. konfigurierbar ist
  - Markdown-Modus als verlässlicher Pfad (kein WYSIWYG-Zwang)
  - aktiv gepflegte Library (kein archiviertes Projekt)

**Lint & AI (bestätigt):**

- **Lint:**
  - `attachmentTargetNotFound` — Body-Link zeigt auf eine Datei, die im `attachments/`-Verzeichnis fehlt.
  - `attachmentAdrNotFound` — Datei trägt die UUID eines nicht existierenden ADR (Waise).
  - `attachmentUnreferenced` — Datei wird von keinem ADR referenziert (Warnung; Aufräumkandidat).
- **AI-Flow:** Das LLM braucht ein Attachment-Tool („Anhang speichern + Link einfügen“) sowie Lesen bestehender Anhänge (Metadaten/Bilder je nach Modell). Uploads aus der SPA und Tool-Uploads benutzen denselben `POST /api/adrs/{adrUuid}/attachments`-Pfad.

### 7.14 Weitere Beschlüsse aus der zweiten Interview-Durchsicht

- **CLI-Command-Surface Tag 1 — minimal:** `init`, `serve`, `adr list`, `adr lint`. **Create/Edit läuft über die SPA (per API)**; keine Create/Edit-Kommandos in der CLI. Der CLI-Fokus bleibt: Der Webservice wird angeboten.
- **SPA-Roadmap:** Tag 1 = **Liste + Details** (inkl. Link-Auflösung auf SPA-Routen). *Hinweis (wichtig):* Das Produkt wird erst richtig nutzbar mit **vollem Editing, LLM (inkl. Editing-Tools und Linting) und RAG** — das sind die nachgelagerten Ausbaustufen, kein „Nice-to-have“.
- **API-Versionierung — vereinfachen:** **Ein OpenAPI-Spec, keine date-versionierten Pfade** (stabile Routen, z. B. unter `/api`). Multi-Spec/Legacy-Spec und die zugehörige Pipeline entfallen; **hey-api-Codegen bleibt** für die SPA.
- **ETag/Optimistic Locking — behalten:** SHA-256, `If-Match`, 412-Flow bleiben Konzept (Konfliktschutz, sobald KI-Tools/API-Schreibvorgänge überlappen).
- **Config — minimalistisch:** Nur Pfad zum ADR-Verzeichnis + AI-Basics (`baseUrl`, `apiKey`-Referenz, `model`) in einer `.decision-forge/config.yml`; Templates/Rest später.
- **Template-System — Tag 1 ohne Templates:** Kein Template-Mechanismus; die Struktur eines neuen ADRs gibt der LLM-Prompt vor (ggf. hartkodierter Default-Body als Startpunkt).

### 7.15 Lokaler Zugriffsschutz (Idee, aus steps.md)

- Kein volles Auth-System (kein OIDC/BFF, keine Benutzerverwaltung) — aber der lokale Service soll nicht schutzlos für jeden lokalen Prozess/Browser-Tab erreichbar sein.
- **Idee:** Der Browser öffnet eine URL mit einem **Key im Fragment** (`#key=…`); Fragmente werden nicht an den Server gesendet. Die SPA tauscht den Key gegen ein **kurzlebiges Access-Token** (z. B. signierter JWT) ein — oder nutzt ihn direkt als API-Key.
- Einordnung: gehört zur Non-functional Baseline in `steps.md`; endgültige Ausgestaltung (Signatur, TTL, Rotation) folgt dort.

## 8. Verbleibende offene Fragen (Stand nach beiden Interview-Durchsichten)

Nur noch eine bewusste Vertagung ist offen:

1. **AI-Provider (F1, vertagt):** OpenRouter (eigener Agent-Loop) vs. OpenCode als AI-Schicht. Vor der Wahl: konkretes Tool-Set definieren und beide Varianten daran bewerten (Konsequenzen für Agent-Architektur, Tool-Scope, Diff-/Confirm-Flow).

Geklärt:

- **Attachments (F2):** Option B — die UUID im Attachment-Namen ist die des referenzierenden ADR (7.7/7.13).
- **Editor-/Renderer-Library:** bewusst offen bis zur Implementierung; die Anforderungen stehen in 7.13.

Aus den Entscheidungen abgeleitete Design-Aufgaben (keine offenen Entscheidungen mehr, aber konkret festzulegen):
- `adr://`-Grammatik exakt festlegen (nur `<uuid>/<kebab-title>.md`, oder auch kanonisch ohne Slug? Kurze UUID-Präfixe als Short-IDs zulässig?) und Regex-/Konvertierungsregeln beidseitig definieren.
- Lint-Regeln anpassen: genau eine einzeilige H1; `supersededBy`-Ziel-Resolution auf `adr://`; alte Regeln (`filenameTitleMismatch`, Body-Link-Target-Check) auf das neue Modell umstellen (Dateisystem: relative, Frontmatter: `adr://`).
- Rename-Flow: bei Title-Änderung den Slug im Dateinamen ändern und den Kebab-Title-Teil in jedem `adr://`-Link aktualisieren — die Referenz bleibt dank UUID auch über diese Änderung hinweg gültig (die UUID ist der Schlüssel).
- Attachment-Auflösung: `adr://attachment/<name>_<ADR-uuid>.<ext>` → Datei über `(ADR-uuid, name)` im `attachments/`-Verzeichnis; Kollisionsprüfung „Name pro ADR eindeutig“; Lint-Regeln `attachmentTargetNotFound`/`attachmentAdrNotFound`/`attachmentUnreferenced`.

## 9. Neuausrichtung (Addendum, 2026-10-30)

Beschlüsse der Neuausrichtung — Details, Entscheidunglog und Slice-Roadmap: [`realignment.md`](realignment.md).

- **§7.1/§7.3 überholt:** Der bestehende Code wird nicht verworfen. Das Projekt wird auf die Reboot-Architektur umgearbeitet („rework, not rebuild“); der Bestand liefert das Walking Skeleton (K-1) bereits.
- **§7.14 (CLI-Command-Surface) korrigiert:** `adr create`/`adr edit` bleiben erhalten, der Server-Befehl heißt weiterhin `web` (kein `serve`); das Template-System bleibt, weil `adr create` es nutzt.
- **§7.12 (Config-Pfad) bestätigt:** `.decision-forge/` bleibt die Konvention (kein Rename zu `.decisionforge/`); N-03/N-16 werden entsprechend angepasst.
- **KI-Details vertagt:** Schreibmodell (sofort + Merge vs. Proposal/Confirm vs. Hybrid), Netzwerk-Tools (Richtung steht: Suche + Fetch wird es geben, per Web-UI abschaltbar), SSE-Events und Modelle werden erst zu Beginn des KI-Slices entschieden — dokumentierte Defaults in `realignment.md` §6.
- **Multi-Org:** wie §7.4 — jetzt auch im Code konsequent entfernt; Türen bleiben passiv offen (kein Org-Konzept in Dateiformat, `adr://`-Grammatik oder Config).
