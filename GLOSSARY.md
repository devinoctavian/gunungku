# GunungKu

Sistem informasi manajemen pendakian, kuota harian jalur, perizinan e-Simaksi, dan pemantauan keselamatan SAR untuk satu Balai Taman Nasional.

## Aktor

**Hiker**:
Pengguna terdaftar yang membuat **Booking** untuk dirinya atau rombongan serta memegang **e-Simaksi**.
_Avoid_: User, guest, climber, customer

**Ranger**:
Petugas lapangan di posko atau pos pendakian yang memverifikasi **Retribution**, mencatat **Check-In**, **Checkpoint Log**, **Check-Out**, memperbarui kondisi cuaca **Trail**, serta memantau **SAR Board**.
_Avoid_: Staff, operator, officer

**Admin**:
Pengelola Balai Taman Nasional yang mengatur master **Trail**, **Checkpoint**, **Daily Quota**, penutupan jalur darurat, dan laporan kunjungan.
_Avoid_: Superadmin, manager

## Jalur & Kuota

**Trail**:
Rute pendakian resmi di dalam taman nasional yang memiliki rangkaian **Checkpoint**, tarif flat **Retribution**, status operasional (`OPEN` atau `CLOSED`), serta kondisi cuaca lapangan (`CERAH`, `BERKABUT`, `HUJAN`, atau `BADAI`) yang diperbarui oleh **Ranger**.
_Avoid_: Route, track, mountain, jalur gunung

**Checkpoint**:
Titik kontrol resmi di sepanjang sebuah **Trail**, mencakup basecamp masuk, pos antara, hingga puncak atau basecamp keluar.
_Avoid_: Posko, station, waypoint

**Daily Quota**:
Batas maksimum jumlah pendaki yang diizinkan memulai pendakian pada satu **Trail** di satu tanggal masuk.
_Avoid_: Slot, capacity, stock

## Perizinan & Retribusi

**Booking**:
Pemesanan izin pendakian resmi untuk satu rombongan (1–10 orang, durasi 1–5 hari) pada satu **Trail** dan tanggal masuk tertentu beserta kontak darurat rombongan. Statusnya berawal `CONFIRMED` (mengunci **Daily Quota**), dapat menjadi `CANCELLED` sebelum keberangkatan (mengembalikan **Daily Quota**), lalu berlanjut ke `CLIMBING` dan `COMPLETED`.
_Avoid_: Order, reservation, ticket, trip

**Booking Member**:
Individu pendaki yang terdaftar dalam satu **Booking** dengan nama lengkap, nomor identitas unik dalam rombongan, nomor telepon, dan penanda ketua rombongan.
_Avoid_: Passenger, participant, member hiker

**e-Simaksi**:
Surat izin masuk kawasan konservasi digital untuk sebuah **Booking** yang memuat kode booking unik, QR code verifikasi, daftar **Booking Member**, dan status pendakian terkini.
_Avoid_: Permit, pass, voucher

**Retribution**:
Estimasi biaya resmi penerimaan negara bukan pajak (PNBP) untuk satu **Booking** yang dihitung dari tarif flat **Trail** dikalikan jumlah **Booking Member** dan durasi hari, lalu diverifikasi status bayarnya (`UNPAID` atau `PAID`) oleh **Ranger** saat **Check-In**.
_Avoid_: Fee, invoice, payment

## Operasional Lapangan & SAR

**Check-In**:
Pencatatan keberangkatan resmi sebuah **Booking** berstatus `CONFIRMED` di basecamp oleh **Ranger** saat **Trail** berstatus `OPEN`, yang memverifikasi **Retribution** dan mengubah status pendakian menjadi aktif di gunung (`CLIMBING`).
_Avoid_: Start, departure, scan-in

**Checkpoint Log**:
Catatan fleksibel (tidak terikat urutan ketat) pergerakan sebuah **Booking** saat melintasi **Checkpoint** tertentu yang direkam oleh **Ranger**; log terbaru menentukan posisi terakhir rombongan di **SAR Board**.
_Avoid_: Tracking event, ping, activity log

**Check-Out**:
Pencatatan kepulangan resmi sebuah **Booking** di basecamp oleh **Ranger** (boleh melalui **Trail** keluar yang berbeda dari jalur masuk) yang menandai pendakian selesai (`COMPLETED`).
_Avoid_: Finish, arrival, scan-out

**SAR Board**:
Tampilan pemantauan keselamatan yang menampilkan semua **Booking** berstatus `CLIMBING`, posisi **Checkpoint Log** terbaru, peringatan **Overdue**, serta peringatan evakuasi bila **Trail** ditutup darurat (`CLOSED`).
_Avoid_: Dashboard, tracker, monitor

**Overdue**:
Kondisi keterlambatan real-time ketika sebuah **Booking** berstatus `CLIMBING` telah melewati batas waktu perkiraan turunnya (pukul 18:00 WIB pada tanggal turun).
_Avoid_: Late, missing, expired
