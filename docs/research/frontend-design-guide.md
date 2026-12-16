# Riset Frontend Design Guide & Anti-Slop Agent Skills — GunungKu

> **Tanggal Riset:** 2026-12-16  
> **Metode:** Inspeksi sumber primer (`SKILL.md`, file referensi, dan metadata repositori via GitHub REST API) terhadap 5 proyek agent skill populer serta kapabilitas plugin bawaan environment.

---

## 1. Konteks & Kriteria Evaluasi GunungKu

Berdasarkan [GLOSSARY.md](../../GLOSSARY.md) dan [docs/adr/0001-go-htmx-monolith.md](../adr/0001-go-htmx-monolith.md), frontend GunungKu memiliki karakteristik khusus yang membedakannya dari proyek SaaS React pada umumnya:

1. **Stack Rendering:** Go (`chi` + `net/http`) + `html/template` (SSR) + HTMX (CDN) + Tailwind CSS (CDN) + Chart.js (CDN) — **zero Node.js frontend build pipeline**.
2. **Dua Tipe Permukaan Kontras:**
   - **Portal Pendaki & e-Simaksi:** publik, verifikasi kuota harian **Trail**, form **Booking**, dan dokumen **e-Simaksi** siap cetak dengan QR SVG.
   - **Operasional Posko & Balai (**SAR Board** & Admin):** padat data, tabel *real-time* via HTMX polling, status kritis **Overdue** & penutupan **Trail** (`CLOSED`), **Admin** laporan Chart.js, serta panel *System Health* (`NODE_NAME` + DB latency).
3. **Ekosistem Agent Aktif:** 27 engineering & productivity skills dari `mattpocock/skills` di `.agents/skills/` (`grill-with-docs`, `to-spec`, `to-tickets`, `implement`, `tdd`, `code-review`, `wizard`), berjalan di Windows.

Oleh karena itu, skill desain eksternal yang dipilih wajib memenuhi 4 syarat:
- **Stack-agnostic / SSR-friendly:** Bekerja murni pada HTML semantik, `html/template`, HTMX, dan Tailwind CSS tanpa mengasumsikan React/Next.js/Vite.
- **Kuat di mode operasional (*Operate*):** Tidak memaksa pola *marketing landing page* ke atas dashboard **SAR Board** dan form **Check-In**.
- **Zero-overlap & zero-bloat dengan `mattpocock/skills`:** Mempunyai batas tanggung jawab yang jelas terhadap `tdd` dan `code-review`.
- **Kompatibel Windows tanpa hook penghambat:** Tidak memasang `Stop` hook berat yang menghalangi siklus red-green-refactor Go di backend.

---

## 2. Perbandingan Sumber Primer (5 Kandidat Populer)

| Kandidat | Sumber Primer & Status (2026-12-16) | Kekuatan Utama | Kecocokan GunungKu | Keputusan |
| :--- | :--- | :--- | :--- | :--- |
| **`pbakaus/impeccable`** | [`pbakaus/impeccable`](https://github.com/pbakaus/impeccable) (`v4.13.16`, ~127k ★, Apache-2.0) | Mode eksplisit (`Persuade`, `Operate`, `Read`, `Experience`), `PRODUCT.md` & `DESIGN.md`, 24 verb (`init`, `shape`, `critique`, `audit`, `polish`, `harden`, `adapt`, `clarify`), `craft-floor.md`, CLI `impeccable.cmd` untuk Windows | **Sangat Tinggi** — `mode-operate.md` dirancang khusus untuk dashboard/alat kerja agar tetap produk-pertama; bekerja murni di level HTML/CSS/Tailwind | **DIPILIH — Core Design Engine** |
| **`vercel-labs/agent-skills` (`web-design-guidelines`)** | [`vercel-labs/agent-skills`](https://github.com/vercel-labs/agent-skills) (`v1.1.0`, ~36k ★; snapshot `vercel-labs/web-interface-guidelines@434b7f9`) | 100+ aturan deterministik (HTML semantik, `aria-live="polite"`, `focus-visible`, form `autocomplete`/`inputmode`/`spellcheck`, `tabular-nums`, pelaporan presisi `file:line`) | **Sangat Tinggi** — Zero overlap dengan `impeccable`; ideal untuk mengaudit template Go `html/template`, atribut HTMX live-region, dan form **Booking** | **DIPILIH — Technical UI & A11y Auditor** |
| **`anthropics/skills` (`frontend-design`)** | [`anthropics/skills`](https://github.com/anthropics/skills) (`skills/frontend-design/SKILL.md`, ~208k ★) | Filosofi anti-slop 2-pass (token + ASCII wireframe sebelum coding), menolak klise cream/terracotta, broadsheet, dan SaaS card kit | **Tercakup** — Konsep intinya sudah diserap dan diperluas jauh lebih operasional oleh `impeccable` | **TIDAK DIPASANG TERPISAH** (hindari tumpang tindih aturan) |
| **`Leonxlnx/taste-skill` (`design-taste-frontend`)** | [`Leonxlnx/taste-skill`](https://github.com/Leonxlnx/taste-skill) (`v2.5.1`, ~129k ★, MIT) | Sangat ketat untuk *company/marketing landing page* ala `figma.com`/`x.ai`; mewajibkan *"one section per screen"*, *"hero alone on first screen"*, dan `Stop` hook Node 22+ `gate.mjs` | **Rendah** — Aturan *one-section-per-screen* dan `Stop` hook Node bertabrakan dengan tabel **SAR Board**, form multi-field, dan siklus TDD Go | **DITOLAK** |
| **`nextlevelbuilder/ui-ux-pro-max-skill`** | [`nextlevelbuilder/ui-ux-pro-max-skill`](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill) (~164k ★, MIT) | Katalog lokal besar (80 style, 194 palette, 74 font pairing, 141 UX rules) yang dicari via `python scripts/search.py` | **Sedang-Rendah** — Menambah ketergantungan Python CLI dan berisiko menarik desain kembali ke preset generik jika sudah ada `DESIGN.md` yang tajam | **DITOLAK** |

### Catatan Bukti Sumber Primer

1. **`pbakaus/impeccable`**:
   - Dari `.agents/skills/impeccable/SKILL.md`: memisahkan permukaan berdasarkan tujuan pengguna (*Persuade*, *Operate*, *Read*, *Experience*), mendukung Windows native (`.agents/skills/impeccable/scripts/impeccable.cmd`), serta mengunci konteks proyek lewat `PRODUCT.md` dan `DESIGN.md`.
   - Dari `.agents/skills/impeccable/reference/mode-operate.md`: menegaskan bahwa pada permukaan *Operate*, *"someone who uses tools like this one should know where everything is before they notice the world. The world lends four things and only these: type, palette, density, and one signature move."* Ini menyelamatkan **SAR Board** dan panel **Admin** dari jebakan "halaman operasional didandani seperti poster".
   - Dari `.agents/skills/impeccable/reference/craft-floor.md`: menetapkan daftar penolakan konkret (*Refuse*) seperti nested cards, kicker/eyebrow di atas heading, garis aksen vertikal di satu sisi kotak bulat, gradient text, emoji sebagai ikon, dan *hero-metric template* klise.
2. **`vercel-labs/agent-skills` (`web-design-guidelines`)**:
   - Dari `skills/web-design-guidelines/SKILL.md` & `references/command.md`: berfokus murni pada audit kode terhadap Web Interface Guidelines (`aria-live="polite"` untuk update asinkron seperti HTMX polling, `<button>` vs `<a>`, `focus-visible:ring-*`, `autocomplete`/`inputmode`/`spellcheck`, `alt=""` dekoratif, dan output ringkas `file:line`). Tidak ada dependensi runtime Node/Python tambahan.
3. **Aset Bawaan Environment (`chrome-devtools-plugin`)**:
   - Plugin `chrome-devtools-plugin` (`chrome-devtools`, `a11y-debugging`, `debug-optimize-lcp`) + subagent `browser` sudah tersedia untuk memverifikasi render nyata pada breakpoint desktop (`1440px`) dan mobile (`390px`), navigasi keyboard, kontras warna, dan bebas horizontal overflow.

---

## 3. Arsitektur Duet Workflow (`mattpocock/skills` × `impeccable` × `web-design-guidelines`)

Integrasi keempat lapisan dirancang dengan batas peran yang tegas agar tidak saling tumpang tindih:

| Fase Proyek | Skill dari `mattpocock/skills` | Skill Desain & Audit | Output Konkret |
| :--- | :--- | :--- | :--- |
| **1. Domain & Design Lock** | `grill-with-docs` (`grilling` + `domain-modeling`) | `impeccable` (`init` konsep -> `PRODUCT.md` & `DESIGN.md`) | `GLOSSARY.md`, `docs/adr/`, `PRODUCT.md`, `DESIGN.md` |
| **2. Spec & Breakdown** | `to-spec` → `to-tickets` | Kontrak UI & komponen merujuk `DESIGN.md` | GitHub Issue Spec + sub-tickets berurutan |
| **3. Build Loop** | `implement` / `implement-spec` + `tdd` | `impeccable/reference/craft-floor.md` + `mode-operate.md` saat menulis `html/template` + HTMX + Tailwind | Test Go (HTTP + MariaDB nyata) hijau + template HTML bersih |
| **4. Multi-Axis Review** | `code-review` (Standards + Spec) | `web-design-guidelines` (audit `file:line` HTML/A11y/Forms) → `impeccable` (`critique` / `harden` / `polish`) → `chrome-devtools` / `browser` | Cek visual `1440px` & `390px`, nol error A11y, siap commit & push |

---

## 4. Blueprint Design Guide Anti-Slop GunungKu (Rancangan Awal `DESIGN.md`)

Blueprint ini menjadi dasar penulisan `PRODUCT.md` dan `DESIGN.md` setelah disetujui pengguna:

### A. Visual World: *Alpine Cartographic Operations*
- **Karakter:** Terinspirasi papan peta topografi Balai Taman Nasional, rambu jalur resmi berdaya baca tinggi, dan instrumen pusat kendali posko SAR.
- **Daylight-First Ground:** Memakai permukaan terang bernuansa mineral/kertas peta agar terbaca jelas pada layar proyektor demo maupun ponsel **Ranger** di lapangan terbuka (menolak dark-mode hacker cliché dan cream `#F4F1EA` + terracotta `#D97757` tell).

### B. Sistem Token Warna (6 Token Inti + 4 State Signals)
- **Canvas Ground:** `#F6F7F4` (mineral off-white hangat-sejuk)
- **Elevated Surface:** `#FFFFFF` (panel, tabel, kartu **e-Simaksi**)
- **Subtle Surface / Tinted Band:** `#ECEFE8` (header tabel, baris filter, header navigasi)
- **Hairline Border:** `#D8DFD4` (pemisah struktural tipis, satu metode elevasi — hindari double border + drop shadow berat)
- **Ink Primary / Secondary:** `#141A17` (slate vulkanik, bukan `#000`/`#111` generik) dan `#47544D` (pada permukaan berwarna, turunkan tinta dari hue permukaan; **dilarang** teks abu-abu netral di atas background berwarna)
- **Primary Brand:** **Deep Pine Forest** `#1B4D3E` (hover `#143B2F`, kontras terhadap putih ≥ 8:1)
- **Semantic State Signals (hanya muncul pada status nyata, bukan dekorasi):**
  - `OPEN` / `PAID` / `COMPLETED` / Healthy: `#15803D` (bg tint `#ECFDF3`)
  - `CLIMBING` / Active Transit: `#1D4ED8` (bg tint `#EFF6FF`)
  - `BERKABUT` / `UNPAID` / Peringatan Tanggal: `#B45309` (bg tint `#FFFBEB`)
  - `OVERDUE` / `CLOSED` / `BADAI` / Evacuation Alert: `#B91C1C` (bg tint `#FEF2F2`)

### C. Tipografi & Hierarki Data
- **UI & Headings:** `Plus Jakarta Sans` (Google Fonts CDN, fallback `system-ui, sans-serif`) — jelas pada ukuran padat tabel maupun judul Bahasa Indonesia, tracking `-0.025em` untuk display heading.
- **Technical / Operational Mono:** `JetBrains Mono` dengan `font-variant-numeric: tabular-nums` — **hanya** untuk data presisi: kode **Booking** (`GNK-...`), NIK, ketinggian (`mdpl`), fraksi **Daily Quota** (`14/50`), stempel waktu WIB, dan telemetry node EC2 (`Web-2 · DB 1.8ms`).

### D. Dua Mode Permukaan & Signature Move
1. **Public / Hiker Surface (`Persuade + Clarity`):**
   - **Above the Fold:** Langsung membuka dengan **Papan Status Trail & Kuota Hari Ini** yang hidup (status `OPEN`/`CLOSED`, cuaca lapangan, sisa kuota tanggal terdekat, dan tombol langsung "Daftar Pendakian"), bukan hero marketing generik dengan 3 kartu fitur simetris.
   - **Alur Booking:** Form satu kolom terstruktur dengan kalkulasi **Retribution** live (Rupiah bulat), baris anggota dinamis (1–10 **Booking Member**), dan ringkasan yang jelas.
   - **e-Simaksi:** Kartu izin resmi bergaya dokumen lapangan siap cetak (`@media print` bersih) dengan QR SVG server-side, daftar **Booking Member**, dan stempel status pendakian.
2. **Ranger SAR Board & Admin Balai Surface (`Operate`):**
   - **Shell:** Side rail navigasi ramping di desktop (drawer/top nav rapi di `390px`), work area lebar dengan filter cepat di atas tabel.
   - **Live HTMX Polling:** Daftar rombongan `CLIMBING` menggunakan `hx-get` + `aria-live="polite"`; tim **Overdue** dan jalur `CLOSED` otomatis naik ke zona prioritas atas.
   - **Signature Move:** *Checkpoint Progress Strip* inline di setiap baris tim aktif (menunjukkan titik **Checkpoint** sepanjang **Trail** hingga posisi **Checkpoint Log** terakhir tanpa modal) + *AWS Node Telemetry Pill* (`Web-X · DB X.Xms`) di pojok header shell untuk verifikasi langsung load balancing & failover.

### E. Anti-Slop Banlist (Wajib untuk Semua Template)
- **Dilarang** font default Inter/Roboto, gradient ungu/biru AI, gradient text, atau background grid/garis dekoratif tanpa konteks peta.
- **Dilarang** kicker/eyebrow ALL-CAPS di atas setiap judul, nomor seksi hiasan (`01` / `02` / `03`), dan `→` menempel pada setiap tombol.
- **Dilarang** grid 3 kartu ikon+judul+teks simetris dan **nested cards** (kartu di dalam kartu).
- **Dilarang** garis aksen vertikal di satu sisi kotak bulat (`border-l-4` pada card `rounded-*`); gunakan full border 1px, tint lembut, atau badge status eksplisit.
- **Dilarang** emoji sebagai ikon UI (`🔥`, `⛰️`, `🚨`); gunakan SVG satu gaya konsisten (`stroke-width="1.75"`, `aria-hidden="true"`).
- **Dilarang** modal pop-up untuk aksi lapangan rutin (**Check-In**, **Checkpoint Log**, **Check-Out** harus bisa dieksekusi langsung dari panel inline atau halaman detail `/simaksi/{booking_code}`).
- **Wajib** `focus-visible:ring-2` pada seluruh elemen interaktif, target sentuh nyaman (≥ 40–44px pada aksi lapangan mobile **Ranger**), serta `prefers-reduced-motion` dihormati.
