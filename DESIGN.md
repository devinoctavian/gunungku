---
name: GunungKu
description: High-Trust Blue OTA Architecture (Booking.com / Trip.com) for National Park Simaksi & SAR control surfaces.
colors:
  brand-navy: "#003B95"
  deep-navy: "#00224F"
  action-blue: "#006CE4"
  action-blue-hover: "#0057B8"
  accent-yellow: "#FFB700"
  soft-blue-tint: "#F0F6FF"
  ground: "#F5F7FA"
  surface: "#FFFFFF"
  border: "#E7E7E7"
  border-control: "#868686"
  ink: "#1A1A1A"
  ink-muted: "#595959"
  state-open: "#006B2B"
  state-open-bg: "#EBF8F0"
  state-climbing: "#003B95"
  state-climbing-bg: "#F0F6FF"
  state-warn: "#9A5500"
  state-warn-bg: "#FFF8E6"
  state-alert: "#CC0000"
  state-alert-bg: "#FFF0F0"
typography:
  sans: '"Plus Jakarta Sans", system-ui, -apple-system, sans-serif'
  mono: '"Inter", system-ui, -apple-system, sans-serif'
  display-tracking: "-0.025em"
---

# Design System: GunungKu (Booking.com / Trip.com OTA Architecture)

## Visual World

Dial: `ENERGY 2 / RHYTHM 2 / MOTION 1`

Mengadopsi arsitektur OTA berkepercayaan tinggi ala **Booking.com** dan **Trip.com** untuk manajemen kuota pendakian dan operasi SAR Taman Nasional: kepadatan data tinggi, hierarki harga PNBP & ketersediaan kuota yang tegas, serta kejelasan operasional di perangkat seluler maupun desktop.

## Color System & Contrast Rules (WCAG 2.1 AA Verified)

- **Brand & Navigation Chrome:** Deep Navy `#003B95` (`#FFFFFF` pada `#003B95` = `10.20:1`) untuk header dan hero band; Deeper Navy `#00224F` (`15.65:1`) untuk pill node aktif dan footer; soft tint `#F0F6FF` (`#003B95` pada `#F0F6FF` = `9.39:1`) untuk highlight ringkasan & menu aktif.
- **Interactive Primary:** Action Blue `#006CE4` (teks putih `4.92:1`), hover `#0057B8` (`6.87:1`).
- **Signature Accent Frame:** Booking Yellow `#FFB700` untuk bingkai floating search bar (`#1A1A1A` pada `#FFB700` = `9.97:1`; dilarang menaruh teks putih di atas kuning).
- **Ground & Elevation:** Ground `#F5F7FA`, elevated card `#FFFFFF`, structural hairline `#E7E7E7`, dan control border `#868686` (`3.64:1` WCAG 1.4.11 pada `#FFFFFF`). Satu layer elevasi per kartu (`border border-[#E7E7E7]`, dengan `shadow-md` khusus pada floating search bar).
- **Ink:** Primary `#1A1A1A` (`17.40:1`) dan secondary `#595959` (`7.00:1`).
- **Semantic State Signals (Data & Status Only):**
  - `OPEN` / `PAID` / `COMPLETED` / Healthy: `#006B2B` pada `#EBF8F0` (`6.12:1`) atau `#008234` pada `#FFFFFF` (`4.95:1`)
  - `CLIMBING` / Active Transit: `#003B95` pada `#F0F6FF` (`9.39:1`)
  - `BERKABUT` / `UNPAID` / Date Mismatch Warning: `#9A5500` pada `#FFF8E6` (`5.40:1`)
  - `OVERDUE` / `CLOSED` / `BADAI` / Evacuation Alert: `#CC0000` pada `#FFF0F0` (`5.32:1`)

## Typography & Data Hierarchy

- **UI & Headings (`Plus Jakarta Sans`):** Keterbacaan copy Bahasa Indonesia yang tegas, heading fluida `.heading-display` (`clamp(1.375rem, 1.1rem + 1.2vw, 2rem)`), body padat `14px`.
- **Precision Numeric & Data (`Inter` dengan `font-variant-numeric: tabular-nums`):** Menggantikan font monospace (sesuai arahan pemilik produk per `R-06`) untuk keterbacaan gaya OTA pada kode booking (`GNK-...`), NIK, elevasi (`mdpl`), kuota (`14/50`), tarif PNBP, timestamp WIB, dan telemetri node di `/admin/health`.
- **Header & Footer Chrome:** Header hanya menampilkan wordmark `GunungKu` tanpa ikon SVG atau subjudul; identitas node EC2 dan ping DB ditayangkan khusus pada `/admin/health`, endpoint JSON `/health`, serta HTTP header `X-GunungKu-Node`.

## Surface Modes

### 1. Public & Hiker Surface (`Persuade + Clarity`)
- **Navy Hero + Floating Yellow Search Bar:** Band navy `#003B95` ringkas dengan floating search bar berbingkai `#FFB700` (`-mt-12`) berisi segmen pilih jalur, rentang hari, dan tombol `#006CE4` `"Cari Kuota"`, diikuti strip verifikasi e-Simaksi.
- **Horizontal Split Trail Cards (Opsi A — Zero Asset):** Kiri menampilkan nama jalur `#003B95`, metadata elevasi, status `OPEN`/`CLOSED`, dan cuaca; kanan menampilkan tarif PNBP bold + total slot tersedia + CTA `#006CE4` `"Pesan Jalur"`; footer kartu menampilkan matriks kalender 7/14 hari.
- **2-Column Sticky Checkout:** Stepper 3 langkah, form 1-10 anggota di kolom kiri, dan kartu **Ringkasan Pendaftaran & PNBP** sticky di kolom kanan.
- **e-Simaksi Boarding Pass:** Header konfirmasi navy `#003B95` dengan QR SVG, detail itinerary, dan mode `@media print` bersih.

### 2. Ranger SAR Board & Admin Extranet (`Operate`)
- **Extranet Shell:** Sidebar operasional putih (`#FFFFFF`, `border-[#E7E7E7]`, item aktif `#F0F6FF`/`#003B95`) di desktop dan collapsible wrap bar di mobile.
- **Live SAR Board:** Polling HTMX 10 detik dengan tombol jeda, `Checkpoint Progress Strip`, serta pinning tim `Overdue` dan evakuasi `CLOSED`.

## Anti-Slop & Accessibility Guardrails

1. Dilarang memakai karakter em dash (`—`) di teks UI, rating/review bintang palsu, atau dark-pattern kelangkaan fiktif (*"X orang sedang melihat"*).
2. Minimal tinggi target sentuh `44px` (`min-h-[44px]`), `cursor: pointer` di base layer CSS, border input/select `#868686`, dan `focus-visible:ring-2 focus-visible:ring-[#006CE4]`.
3. Tidak ada one-sided accent bar (`border-l-4`), tidak ada nested bordered cards, tidak ada emoji sebagai ikon UI, dan tidak ada modal untuk aksi posko rutin.
