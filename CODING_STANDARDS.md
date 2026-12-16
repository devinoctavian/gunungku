# Coding Standards (Reviewer Judgement)

Dokumen ini khusus memuat aturan berbasis judgement untuk tahap review yang tidak dapat digantikan oleh linter atau tes mekanis (pengecekan mekanis sudah dijalankan di `internal/web/ui_guidelines_test.go`, `go vet`, dan `scripts/check.ps1`).

## Database & Concurrency

- Setiap mutasi kuota (booking dan cancel/pembebasan kuota) wajib berada dalam satu transaksi InnoDB yang mengunci baris `trail_quotas` menggunakan `SELECT ... FOR UPDATE` ([ADR-0002](docs/adr/0002-mariadb-pessimistic-quota-locking.md)).
- Integration test harus menguji langsung database MariaDB/MySQL InnoDB melalui `TEST_DB_DSN` tanpa mock SQL agar locking, constraint, dan migrasi benar-benar terverifikasi.

## Stateless Web & HTMX

- Node web wajib stateless lintas EC2: simpan autentikasi hanya di cookie JWT `HttpOnly` (`SameSite=Lax`) tanpa session store in-memory ([ADR-0003](docs/adr/0003-stateless-jwt-cookie-auth.md)), dan derive status `Overdue` pada query tanpa background worker ([ADR-0004](docs/adr/0004-no-background-workers.md)).
- Render fragmen HTMX melalui `a.renderPartial`. Jika filter/aksi partial perlu memperbarui URL browser, kirim header server `HX-Push-Url` ke rute halaman penuh (bukan rute `/partials/*`).

## UI & A11y Craft

- Pertahankan konsistensi visual Booking.com / Trip.com OTA (*High-Trust Blue OTA Architecture*) sesuai `PRODUCT.md`, `DESIGN.md`, serta `.agents/skills/impeccable/reference/craft-floor.md` (dan `mode-operate.md` untuk permukaan `/ranger*` dan `/admin*`).
- Hindari nested bordered card di dalam card utama dan pastikan setiap aksi destruktif (seperti pembatalan booking atau penutupan jalur darurat) memiliki dialog konfirmasi eksplisit.
