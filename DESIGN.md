---
name: GunungKu
description: Alpine Cartographic Operations — daylight-first National Park Simaksi & SAR control surfaces.
colors:
  ground: "#F6F7F4"
  surface: "#FFFFFF"
  subtle: "#ECEFE8"
  border: "#D8DFD4"
  border-control: "#829088"
  ink: "#141A17"
  ink-muted: "#47544D"
  pine: "#1B4D3E"
  pine-hover: "#143B2F"
  state-open: "#15803D"
  state-open-bg: "#ECFDF3"
  state-climbing: "#1D4ED8"
  state-climbing-bg: "#EFF6FF"
  state-warn: "#B45309"
  state-warn-bg: "#FFFBEB"
  state-alert: "#B91C1C"
  state-alert-bg: "#FEF2F2"
typography:
  sans: '"Plus Jakarta Sans", system-ui, -apple-system, sans-serif'
  mono: '"JetBrains Mono", ui-monospace, SFMono-Regular, monospace'
  display-tracking: "-0.025em"
---

# Design System — GunungKu (*Alpine Cartographic Operations*)

## Visual World

Dial: `ENERGY 1 / RHYTHM 2 / MOTION 1`

Inspired by National Park topographic map boards, high-legibility trail signage, and mountain SAR command centers. Surfaces are **daylight-first** (`#F6F7F4` mineral canvas) so pages remain crisp both on outdoor basecamp devices under sunlight and on classroom/demo projectors.

## Color System & Contrast Rules

- **Ground & Elevation:** Mineral canvas `#F6F7F4`, elevated surface `#FFFFFF`, subtle control/header tint `#ECEFE8`, structural 1px hairline border `#D8DFD4`, and control border `#829088` (`3.34:1` non-text contrast on `#FFFFFF`, WCAG 1.4.11). Declare elevation once per container (1px hairline border OR soft offset shadow, never both).
- **Ink:** Primary volcanic slate `#141A17` and secondary `#47544D`. Maintain body contrast `>= 4.5:1` and large text `>= 3:1`. On colored status badges/banners, tint secondary text from that surface's hue—never neutral gray.
- **Primary Brand:** Deep Pine Forest `#1B4D3E` (hover `#143B2F`) for primary CTAs, active navigation indicators, and **e-Simaksi** authority headers.
- **Semantic State Signals (Data & Status Only — Never Decoration):**
  - `OPEN` / `PAID` / `COMPLETED` / Healthy: `#15803D` on `#ECFDF3`
  - `CLIMBING` / Active Transit: `#1D4ED8` on `#EFF6FF`
  - `BERKABUT` / `UNPAID` / Date Mismatch Warning: `#B45309` on `#FFFBEB`
  - `OVERDUE` / `CLOSED` / `BADAI` / Evacuation Alert: `#B91C1C` on `#FEF2F2`

## Typography & Data Hierarchy

- **UI & Headings (`Plus Jakarta Sans`):** Clear Indonesian copy legibility, display headings with `-0.025em` tracking and balanced wrapping, body measure `65–75ch`.
- **Operational Monospace (`JetBrains Mono` with `font-variant-numeric: tabular-nums`):** Strictly reserved for precision fields—booking codes (`GNK-...`), NIK, elevations (`mdpl`), quota fractions (`14/50`), WIB timestamps, and EC2/DB telemetry (`Web-2 · DB 1.8ms`).

## Surface Modes

### 1. Public & Hiker Surface (`Persuade + Clarity`)
- **Above the Fold:** Opens directly with the live **Trail** Status & **Daily Quota** board (status `OPEN`/`CLOSED`, weather, remaining slots, direct **Booking** trigger)—no cliché SaaS hero with 3 identical icon cards.
- **Booking Flow:** Single-column structured form with dynamic 1–10 **Booking Member** rows, unique identity validation, and a live **Retribution** breakdown summary.
- **e-Simaksi Document:** Official printable permit layout (`@media print` clean) featuring the server-rendered SVG QR code, full **Booking Member** roster, and current climbing status.

### 2. Ranger SAR Board & Admin Balai Surface (`Operate`)
- **Shell:** Clean desktop side-rail navigation (collapsing cleanly on `390px` mobile) and wide work area with inline table filters.
- **Live SAR Board:** HTMX polling partial (`aria-live="polite"`) displaying active `CLIMBING` teams, pinning **Overdue** teams and `CLOSED`-trail evacuation warnings at the top.
- **Signature Moves:**
  1. *Checkpoint Progress Strip* inline on each active **Booking** row showing ordered **Checkpoint** nodes up to the latest **Checkpoint Log** without hiding actions inside modals.
  2. *AWS Node Telemetry Pill* (`NODE_NAME` + DB ping latency) persistently rendered in the shell header/footer as real operational telemetry.

## Interaction, HTMX & Accessibility Floor

- Interactive elements must use semantic `<button>` (actions) and `<a>` (navigation) with visible `focus-visible:ring-2 focus-visible:ring-[#1B4D3E]` rings; never `outline-none` without replacement.
- Field actions for **Ranger** (**Check-In**, **Checkpoint Log**, **Check-Out**) require comfortable touch targets (`>= 40px` height) and inline execution—no modal dialogs for routine operations.
- Form inputs require explicit clickable `<label for>`, `autocomplete`, appropriate `type`/`inputmode`, `spellcheck="false"` on booking codes/NIK/emails, and inline field errors.
- Decorative SVGs require `aria-hidden="true"`; icon-only controls require `aria-label`. Respect `prefers-reduced-motion`.

## Anti-Slop Banlist (Strictly Enforced)

1. No default Inter/Roboto stacks, no purple/cyan AI gradients, and no gradient text.
2. No symmetrical 3-card icon+heading+text marketing grids and no nested cards.
3. No ALL-CAPS eyebrow/kicker labels above headings and no decorative `01 / 02 / 03` section numbers.
4. No one-sided accent bars (`border-l-4`) on rounded boxes; use full 1px borders, soft semantic tints, or explicit status pills.
5. No emoji as UI icons (`🔥`, `⛰️`, `🚨`); use crisp single-weight SVGs (`stroke-width="1.75"`).
6. No modal pop-ups for routine **Check-In**, **Checkpoint Log**, or **Check-Out** actions.
