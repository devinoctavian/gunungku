# GunungKu

Sistem Informasi Manajemen Pendakian, Kuota Jalur & Keselamatan Gunung (*Smart Simaksi & SAR Tracker*) — Go (`chi` + `net/http`) + `html/template` + HTMX + Tailwind CSS + MariaDB, deployed on AWS ALB + 4× EC2 Web + 1× EC2 MariaDB.

## Agent skills

### Issue tracker

Issues and specs live in this repo's GitHub Issues via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role triage label vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout (`GLOSSARY.md` and `docs/adr/` at repo root). See `docs/agents/domain.md`.

## Git workflow

Make small, atomic commits and push automatically to `origin` after each logical milestone without waiting for manual confirmation.
