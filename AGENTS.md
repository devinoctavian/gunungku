# GunungKu

Sistem Informasi Manajemen Pendakian, Kuota Jalur & Keselamatan Gunung (*Smart Simaksi & SAR Tracker*) — Go (`chi` + `net/http`) + `html/template` + HTMX + Tailwind CSS + MariaDB, deployed on AWS ALB + 4× EC2 Web + 1× EC2 MariaDB.

## Agent skills

### Issue tracker

Issues and specs live in this repo's GitHub Issues via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role triage label vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout (`GLOSSARY.md` and `docs/adr/` at repo root). See `docs/agents/domain.md`.

### Frontend design & UI audit

Before creating or editing UI templates, read `PRODUCT.md`, `DESIGN.md`, and `.agents/skills/impeccable/reference/craft-floor.md` (plus `mode-operate.md` for **SAR Board** and **Admin** screens). Review UI changes with `.agents/skills/antislop/SKILL.md` (plus `antislop-*` modules), `.agents/skills/web-design-guidelines/SKILL.md` (`file:line` HTML/A11y/HTMX/form audit), and `impeccable` (`critique`/`polish`/`harden`), alongside `code-review`.

## Verification & coding standards

Run `.\scripts\check.ps1` (or `go vet ./...` and `go test -p 1 -count=1 ./...` — `-p 1` is required because packages share `gunungku_test`).
Reviewer judgement standards live in `CODING_STANDARDS.md`.

## Git workflow

Make small, atomic commits and push automatically to `origin` after each logical milestone without waiting for manual confirmation.
