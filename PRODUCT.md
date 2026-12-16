# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Go (`chi` + `net/http`) + `html/template` (SSR) + HTMX (CDN) + Tailwind CSS (CDN) + Chart.js (CDN) + MariaDB (InnoDB), deployed on AWS ALB + 4× EC2 Web + 1× EC2 MariaDB.

## Users

Three authenticated operational roles plus public read-only visitors operating from mobile/desktop browsers and outdoor basecamp devices:

- **Hiker:** Registered climbers booking **Trail** permits for 1–10 **Booking Member**s and presenting their digital **e-Simaksi**.
- **Ranger:** Field personnel at basecamps and trail posts verifying **Retribution**, recording **Check-In**, **Checkpoint Log**, and **Check-Out**, updating **Trail** weather conditions, and monitoring the **SAR Board**.
- **Admin:** National Park managers maintaining **Trail**s, **Checkpoint**s, **Daily Quota**s, emergency `CLOSED` toggles, PNBP reports, and node health telemetry.
- **Public Visitors:** Anyone checking live **Trail** status, weather, and **Daily Quota** availability or verifying an **e-Simaksi** code read-only without logging in.

## Product Purpose

Eliminate daily quota overbooking during concurrent booking spikes ("war kuota"), digitize **e-Simaksi** permitting and **Retribution** verification, and provide real-time **SAR Board** visibility with **Overdue** and emergency **Trail** closure alerts across a highly available multi-node AWS web tier.

## Positioning

A single-binary Go monolith with zero Node.js, Nginx, or Redis overhead: InnoDB pessimistic row-level quota locking (`SELECT ... FOR UPDATE`), stateless signed JWT `HttpOnly` cookies surviving EC2 failover without ALB sticky sessions, and real-time derived **Overdue** queries with zero background workers.

## Operating Context

- Models one National Park with multiple official **Trail**s (`OPEN` or `CLOSED`, weather `CERAH`/`BERKABUT`/`HUJAN`/`BADAI`).
- **Hiker** books 1–10 **Booking Member**s (unique identity numbers per **Booking**, team-level emergency contact) for 1–5 days in `Asia/Jakarta` (WIB), immediately receiving a `CONFIRMED` **e-Simaksi** (`expected_return_at = exit_date 18:00 WIB`).
- **Ranger** executes **Check-In** (only when **Trail** is `OPEN`, with visual date-mismatch warning if today differs from `climb_date`, verifying **Retribution** `PAID`), flexible-order **Checkpoint Log**s, and cross-**Trail** **Check-Out** (`COMPLETED`).
- **Admin** manages master data, triggers emergency `CLOSED` states (blocking new bookings/Check-Ins while keeping **Checkpoint Log**/**Check-Out** open for active `CLIMBING` teams with evacuation warnings), views Chart.js PNBP/visit reports, and monitors AWS node health.

## Capabilities and Constraints

- Strictly follow domain terminology in `GLOSSARY.md` and architectural constraints in `docs/adr/0001`–`0004`.
- Enforce `http.Server.IdleTimeout >= 75s` (above AWS ALB 60s default) and DB pool cap `SetMaxOpenConns(15)` per EC2 node.
- Render **e-Simaksi** QR codes server-side in pure Go as SVG without CGO or third-party QR CDNs.
- Surface truthful live telemetry (`NODE_NAME`/hostname + DB ping latency in the shell telemetry pill and `sql.DBStats` in **Admin** System Health).

## Brand Commitments

Authoritative, high-trust operational National Park OTA precision (inspired by Booking.com/Trip.com information clarity) with direct Indonesian UX copy, high daylight readability, zero fake urgency/reviews, and zero generic AI slop.
