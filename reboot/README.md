# DecisionForge

Architecture decisions, documented where they belong — and kept usable.

DecisionForge is a workspace for Architecture Decision Records (ADRs) that stay in your repository as plain Markdown files, versioned by Git like everything else you build. Around that corpus it adds the things teams actually miss: a way to find past decisions, tooling that keeps records consistent, and AI assistance that helps you write and revise them in place instead of producing text you have to copy around.

## The problem it solves

Decisions get made every day, but they rarely get documented. When they do, the record ends up in a wiki nobody reads, in a chat thread from six months ago, or in a design document that was never updated. New team members reverse-engineer the reasoning; seasoned ones repeat it in every onboarding; and AI coding assistants guess at conventions because nobody can point them to the decisions behind them.

ADRs fix the writing part. DecisionForge fixes the part that usually breaks afterwards.

## What you get

**Records that last.** Every decision is a normal Markdown file with structured metadata, living next to the code it describes. Readable in any editor, diffable in any review, versioned by the repository you already have. Nothing is locked into a proprietary format or platform.

**References that don't break.** Records keep stable identities, so renaming or reorganizing them doesn't leave dangling references. Cross-references between decisions stay intact, and seeing which decisions build on or replace each other is part of the workflow rather than a manual chore.

**A corpus you can actually query.** Full-text search is the baseline; semantic search lets you ask in your own words and still surface the right decision — including the ones whose exact wording you've forgotten.

**AI that works on the record.** Rather than generating a draft for you to paste elsewhere, the assistant can read your existing decisions, check them for consistency, resolve references, and edit the Markdown directly. You review the changes before they land. It understands the conventions of your corpus because it works within the same files you do.

**Consistency without policing.** Statuses, supersessions, and links are validated automatically. Problems surface while you're writing, not in a review two weeks later.

**Zero infrastructure.** Everything runs on your machine, in your project. No server to operate, no account to create, no separate service holding your records. With nothing to deploy and nothing to sign up for, getting started is a single command and the exit is just your files.

## How you work with it

Use the terminal for the everyday work — creating a record, listing what's there, checking the corpus for problems. When a visual overview or the AI workflow fits better, open the local web interface, which offers browsing, editing, search, and the assistant in one place. Both operate on the same files in the same repository; you can switch freely at any point.

## Status

DecisionForge is in early development, and the interfaces are still taking shape. It is built for international teams from day one: documentation and terminal output in English, a multilingual web interface.
