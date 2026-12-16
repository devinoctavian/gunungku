# Single-Binary Go Monolith with Server-Rendered Templates and HTMX

We build GunungKu as a single Go (`chi` + `net/http`) binary serving `html/template` pages enhanced with HTMX, Tailwind CSS CDN, and Chart.js CDN, deployed directly behind AWS ALB on port `:8080` without Nginx inside each EC2 instance.

## Considered Options

- **Laravel / Node.js + Nginx + React SPA**: heavier per-node RAM footprint on small EC2 instances, extra reverse-proxy tier to maintain across 4 AMI clones, and separate frontend build pipeline.
- **Go monolith + HTMX**: single cross-compiled Linux binary (~15–30 MB idle RAM), zero frontend build step, and live SAR Board polling via HTMX without SPA state complexity.

## Consequences

- Every web instance must configure `http.Server.IdleTimeout >= 75s` (above AWS ALB's default 60s idle timeout) to avoid intermittent `502 Bad Gateway` errors.
