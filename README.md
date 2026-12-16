# GunungKu — Smart Simaksi & SAR Tracker

Sistem Informasi Manajemen Pendakian, Kuota Jalur & Keselamatan Gunung berbasis **Go (`chi` + `net/http`) + `html/template` + HTMX + Tailwind CSS + MariaDB**, dirancang untuk arsitektur high-availability **AWS Application Load Balancer (ALB) + 4× EC2 Web + 1× EC2 MariaDB**.

## Fitur Utama

- **Papan Kuota Jalur Real-Time & e-Simaksi:** Monitoring sisa kuota harian lintas jalur serta e-Simaksi lengkap dengan QR Code SVG server-side (`GNK-*`).
- **Booking "War Kuota" Anti-Overselling:** Transaksi MariaDB InnoDB dengan `SELECT ... FOR UPDATE` untuk mencegah tabrakan alokasi kuota saat lonjakan request serentak.
- **Autentikasi Stateless Lintas Node:** JWT HS256 dalam cookie `HttpOnly` (`SameSite=Lax`) sehingga sesi pengguna bertahan mulus meski request berpindah antar node `Web-1` s.d. `Web-4`.
- **Operasional Ranger & Live SAR Board:** Check-in/check-out rombongan via QR/kode booking, log checkpoint pendakian, status cuaca & penutupan jalur darurat, serta polling HTMX otomatis setiap 10 detik untuk deteksi rombongan `Overdue`.
- **Konsol Admin Balai & Health Check:** Manajemen kuota harian, status jalur/pos, laporan PNBP (Chart.js), dan indikator identitas node (`X-GunungKu-Node`).

## Quickstart Lokal

1. Salin konfigurasi environment contoh:
   ```bash
   cp .env.example .env
   ```
   Sesuaikan `DB_DSN` dan `TEST_DB_DSN` di `.env` (dapat memakai database MariaDB dari Docker lewat `docker compose up -d` di port `3307`, atau instance MariaDB/MySQL lokal di port `3306` dengan database `gunungku` dan `gunungku_test`).

2. Jalankan server web (migrasi dan demo seed berjalan otomatis saat `RUN_SEED=true`):
   ```bash
   go run ./cmd/server
   ```
   Akses aplikasi di `http://localhost:8080`.

3. Akun demo bawaan (saat `RUN_SEED=true`):

| Peran | Email | Password |
| :--- | :--- | :--- |
| Admin Balai | `admin@gunungku.id` | `gunungku-admin` |
| Ranger | `ranger@gunungku.id` | `gunungku-ranger` |
| Pendaki | `pendaki@gunungku.id` | `gunungku-hiker` |

## Pengujian

Integration test berjalan langsung terhadap instance MariaDB/MySQL InnoDB (`TEST_DB_DSN`). Gunakan `-p 1` agar paket-paket pengujian tidak saling berebut skema pada database uji yang sama:

- Windows PowerShell (vet, test, cross-compile Linux, dan cek LF):
  ```powershell
  .\scripts\check.ps1
  ```
- Linux / macOS / WSL (`Makefile`):
  ```bash
  make vet && make test
  ```
- Atau manual:
  ```bash
  go vet ./...
  go test -p 1 -count=1 -v ./...
  ```

## Simulasi War-Kuota Load Test

Gunakan CLI `cmd/loadtest` untuk mensimulasikan lonjakan pemesanan serentak dan memverifikasi integritas kuota serta distribusi node di belakang load balancer:

```bash
go run ./cmd/loadtest -url http://127.0.0.1:8080 -trail gunung-putri -n 50 -members 2
```

Saat dijalankan terhadap AWS ALB, ringkasan terminal menampilkan jumlah `201 Created`, `409 Conflict`, latensi, dan distribusi header `X-GunungKu-Node`.

## Deployment AWS (ALB + 4× EC2 Web + 1× EC2 MariaDB)

Gunakan wizard interaktif yang akan memandu pembuatan Security Group, 1× EC2 MariaDB, Golden Node `Web-1`, cloning AMI ke `Web-2..Web-4`, ALB, dan verifikasi live demo (menyimpan variabel AWS ke `.env.aws`):

```bash
bash scripts/aws-deploy-wizard.sh
```

File pendukung deployment di [`deploy/aws/`](deploy/aws/):
- [`deploy/aws/gunungku.service`](deploy/aws/gunungku.service) — systemd unit untuk binary `/usr/local/bin/gunungku` dengan `EnvironmentFile=/etc/gunungku.env`.
- [`deploy/aws/mariadb-gunungku.cnf`](deploy/aws/mariadb-gunungku.cnf) — tuning InnoDB (`innodb_buffer_pool_size=256M`, `max_connections=120`, `bind-address=0.0.0.0`).

## Struktur Proyek

```text
gunungku/
├── cmd/
│   ├── server/                  # Entrypoint HTTP server GunungKu
│   └── loadtest/                # CLI simulasi concurrency War-Kuota
├── internal/
│   ├── auth/                    # Stateless HS256 JWT & password hashing
│   ├── config/                  # Loader .env & zona waktu Asia/Jakarta
│   ├── db/                      # Koneksi pool, migrasi SQL, dan demo seed
│   ├── loadtest/                # Engine load test paralel
│   ├── qr/                      # Generator QR Code SVG server-side
│   └── web/
│       ├── app.go               # Inisialisasi App & konfigurasi http.Server
│       ├── routes.go            # Routing Chi & endpoint /health
│       ├── middleware.go        # Node header, JWT context, dan RBAC
│       ├── render.go            # Embed templates, parser, dan helper render
│       ├── handler_*.go         # Handler per domain + integration tests
│       └── templates/
│           ├── layouts/         # Base HTML shell (base.html)
│           ├── pages/           # Halaman penuh (public, auth, hiker, ranger, admin, error)
│           └── partials/        # Fragmen HTMX (quota_board, sar_board, admin_health_panel)
├── deploy/
│   ├── aws/                     # Unit systemd & konfigurasi tuning MariaDB EC2
│   └── docker/                  # Init SQL untuk Docker MariaDB lokal
├── scripts/                     # check.ps1 & aws-deploy-wizard.sh
├── docs/                        # ADR, panduan agent, dan riset desain
├── .github/workflows/           # CI GitHub Actions (MariaDB + go test -p 1)
├── Makefile                     # Shortcut build/test lintas platform
├── AGENTS.md                    # Panduan ringkas agent & workflow
├── CODING_STANDARDS.md          # Standar review berbasis judgement
├── GLOSSARY.md                  # Kosakata domain kanonik
├── PRODUCT.md                   # Spesifikasi produk & persona
└── DESIGN.md                    # Design system Alpine Cartographic Operations
```

## Dokumentasi Arsitektur & Desain

- Domain Glossary: [`GLOSSARY.md`](GLOSSARY.md)
- Product & Design Guide: [`PRODUCT.md`](PRODUCT.md), [`DESIGN.md`](DESIGN.md)
- Architecture Decision Records: [`docs/adr/`](docs/adr/)
