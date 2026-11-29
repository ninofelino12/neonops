# Prompt Pembuatan Aplikasi NeonOps

Anda adalah software architect dan senior full-stack engineer. Bangun aplikasi web production-ready bernama **NeonOps — Neon Data Management**, yaitu command center untuk mengelola data PostgreSQL yang berjalan di Neon.

## Tujuan produk

Buat dashboard internal yang memungkinkan engineer atau database operator melihat status koneksi Neon, menjelajahi schema dan tabel, membaca serta mengubah baris data, menjalankan query SQL read-only, dan mengekspor data ke CSV.

Aplikasi harus terasa seperti tool operator database yang cepat, jelas, dan aman. Jangan membuat landing page marketing. Fokus pada workflow operasional harian dan data density yang nyaman.

## Stack wajib

### Backend

- Gunakan **Golang 1.22+**.
- Gunakan `net/http` dari standard library sebagai HTTP server.
- Gunakan `github.com/jackc/pgx/v5/pgxpool` untuk koneksi PostgreSQL.
- Gunakan `embed.FS` untuk meng-embed frontend static ke binary Go.
- Jangan gunakan framework backend besar jika tidak diperlukan.
- Server harus listen pada `0.0.0.0:$PORT`.
- Default `PORT` adalah `3000`.
- Connection string wajib dibaca dari environment variable `DATABASE_URL`.
- Jangan menaruh connection string atau password database di source code, frontend, log, commit, atau response API.

### Frontend

- Gunakan HTML, CSS, dan vanilla JavaScript atau framework frontend ringan tanpa kompleksitas yang tidak perlu.
- Frontend harus dapat di-embed dan disajikan oleh binary Go.
- Semua URL aplikasi harus root-relative.
- Buat UI responsive untuk desktop, tablet, dan mobile.
- Jangan menambahkan gambar dekoratif yang tidak membantu workflow admin database.

### Deployment

- Sediakan `Dockerfile` multi-stage.
- Stage build mengunduh dependency Go dan menghasilkan binary production.
- Stage runtime menggunakan image minimal.
- Sediakan `.env.example` tanpa secret nyata.
- Sediakan `GET /livez` yang selalu merespons HTTP 200 selama proses hidup.
- Sediakan `GET /healthz` untuk memeriksa koneksi database secara jujur.
- Sediakan `public/manus-routes.json` atau manifest route yang sesuai platform deployment.
- Jangan mengaktifkan public access tanpa authentication API.

## Gaya visual

Gunakan arah desain **Midnight Observatory / Signal Control Room**:

- Background graphite/navy gelap.
- Signature color lime signal sekitar `#c8f169`.
- Cyan untuk informasi dan status teknis.
- Amber untuk warning.
- Red untuk error atau destructive action.
- Gunakan panel dengan border tipis, grid koordinat halus, status beacon, metric cards, dan typography teknis.
- Gunakan font system fallback; heading dapat memakai gaya geometric sans dan data/SQL memakai monospace.
- Hindari dashboard generik berbentuk grid kosong. Buat layout dengan sidebar operator, top context bar, metric row, table catalog, dan workspace aktif.
- Animasi singkat 160–220ms. Pulse hanya untuk status koneksi.
- Semua state loading, empty, offline, error, dan success harus dirancang dengan baik.

## Struktur halaman

### Sidebar

Tampilkan:

- Wordmark `NEONOPS`.
- Subtitle `DATA COMMAND CENTER`.
- Status koneksi aktif.
- Label `POSTGRESQL / HEALTHY` jika database tersambung.
- Navigasi:
  - Overview
  - Tables
  - Query console
- Footer kecil dengan identitas workspace.

### Header

Tampilkan:

- Breadcrumb workspace.
- Judul halaman aktif.
- Tombol refresh.
- Tombol membuka SQL console.

### Overview

Tampilkan hero message seperti:

> Know your data. Move with confidence.

Sediakan metric cards untuk:

- Connection.
- Schemas.
- Tables.
- Estimated rows.

Tampilkan:

- Waktu health check terakhir.
- Daftar tabel pada schema aktif.
- Estimasi jumlah rows.
- Ukuran tabel.
- Quick action browse table.
- Quick action run safe query.
- Quick action export active table.
- Informasi bahwa connection string hanya berada di server.

Jika database belum terhubung, jangan membuat aplikasi crash. Tampilkan dashboard shell dalam offline state dengan pesan konfigurasi `DATABASE_URL`.

### Table browser

Sediakan:

- Schema selector.
- Nama tabel aktif.
- Informasi schema, jumlah kolom, dan primary key.
- Column chips berisi nama kolom dan tipe data.
- Search input.
- Filter search berdasarkan kolom.
- Tombol refresh.
- Tombol `New row`.
- Tombol `Export CSV`.
- Tabel data dengan header sticky.
- Pagination.
- Total rows.
- Empty state jika tabel tidak memiliki data.
- Error state jika query gagal.

### Row editor

Buat modal untuk insert dan update row.

Field harus menampilkan:

- Nama kolom.
- Tipe data.
- Status primary key.
- Status nullable.
- Default value jika tersedia.

Aturan editor:

- Saat update, primary key harus disabled.
- Saat insert, field kosong yang memiliki database default jangan dikirim dalam payload.
- Nilai kosong harus dibedakan dengan nilai string kosong yang valid.
- Aksi delete harus meminta konfirmasi eksplisit.
- Tampilkan toast setelah insert, update, delete, atau error.

### Query console

Buat workspace SQL dengan:

- Editor text area monospace.
- Contoh query awal untuk membaca `information_schema.tables`.
- Tombol run query.
- Shortcut `Cmd/Ctrl + Enter`.
- Tombol clear.
- Status Ready, Running, Complete, atau Error.
- Result set table.
- Jumlah rows hasil query.
- Hint bahwa query read-only dan dibatasi panjangnya.

Query console hanya boleh menerima query yang secara konseptual read-only:

- `SELECT`
- `WITH` yang menghasilkan read-only query
- `EXPLAIN`

Implementasikan pertahanan berlapis:

1. Tolak query kosong.
2. Tolak multi-statement.
3. Batasi panjang query.
4. Jalankan query dalam transaksi PostgreSQL dengan access mode `READ ONLY`.
5. Tolak query mutasi seperti `INSERT`, `UPDATE`, `DELETE`, `DROP`, `ALTER`, `TRUNCATE`, dan data-modifying CTE.
6. Tambahkan batas row atau result size agar query besar tidak menghabiskan memory dan bandwidth.
7. Jangan hanya bergantung pada validasi prefix string.

### CSV export

Sediakan export tabel aktif ke CSV dengan:

- Header sesuai nama kolom.
- Escape koma, kutip, carriage return, dan newline.
- Filename aman dari schema dan table name.
- Context cancellation.
- Batas ukuran atau row untuk mencegah export tidak terbatas.

## Endpoint backend minimum

Implementasikan endpoint berikut:

| Method | Endpoint | Fungsi |
|---|---|---|
| GET | `/livez` | Liveness proses, selalu 200 jika server hidup |
| GET | `/healthz` | Status koneksi database |
| GET | `/api/overview` | Versi PostgreSQL dan metrics overview |
| GET | `/api/schemas` | Daftar schema non-system |
| GET | `/api/tables?schema=...` | Daftar base table |
| GET | `/api/table?schema=...&table=...` | Metadata kolom dan primary key |
| GET | `/api/rows?...` | Rows dengan pagination, search, filter |
| POST | `/api/rows` | Insert row |
| PUT | `/api/rows` | Update row berdasarkan primary key |
| DELETE | `/api/rows` | Delete row berdasarkan primary key |
| GET | `/api/export?...` | Export tabel ke CSV |
| POST | `/api/query` | Query read-only |

Gunakan response JSON konsisten, misalnya:

```json
{
  "error": "human-readable error message"
}
```

Tambahkan `X-Request-ID` pada response untuk membantu debugging.

## Aturan database dan SQL safety

- Gunakan `information_schema.schemata` untuk daftar schema.
- Gunakan `information_schema.tables` untuk daftar base table.
- Gunakan `information_schema.columns` untuk metadata kolom.
- Gunakan `information_schema.table_constraints` dan `key_column_usage` untuk primary key.
- Gunakan `pg_stat_user_tables` untuk estimasi row.
- Gunakan `pg_total_relation_size` untuk ukuran tabel.
- Jangan menampilkan `pg_catalog` atau `information_schema` pada catalog user-facing.
- Validasi schema, table, dan column identifier dengan allowlist karakter.
- Quote identifier menggunakan helper yang aman.
- Selalu gunakan parameter query untuk nilai user.
- Jangan membangun SQL value dengan string concatenation.
- Jangan menjalankan mutation pada tabel tanpa primary key.
- Untuk composite primary key, wajibkan seluruh komponen PK.
- Update/delete tidak boleh dapat memengaruhi lebih dari satu row.
- Tolak kolom yang tidak dikenal.
- Tolak perubahan primary key pada editor MVP.

## Security minimum

Implementasikan hal berikut:

- Output database yang dirender ke HTML wajib di-escape untuk mencegah stored XSS.
- Jangan menggunakan `innerHTML` untuk data eksternal tanpa escaping yang benar.
- Validasi attribute context dan text context secara aman.
- Jangan mengembalikan secret database dalam error.
- Jangan mengandalkan visibility page platform sebagai autentikasi API.
- Tambahkan middleware authentication sebelum public deployment.
- Tambahkan authorization berbasis role minimal:
  - `viewer`: read dan export.
  - `editor`: viewer + insert/update.
  - `admin`: editor + delete + query console.
- Tambahkan CSRF protection untuk mutation.
- Tambahkan rate limit untuk SQL console dan export.
- Tambahkan audit log untuk semua insert, update, delete, dan query.
- Gunakan secure, HttpOnly, SameSite cookie untuk session.
- Sediakan konfigurasi CORS yang restrictive.

Jika authentication belum diimplementasikan, tandai aplikasi sebagai internal-only dan jangan menjadikannya public.

## Error state wajib

UI harus menangani:

- `DATABASE_URL` belum dikonfigurasi.
- Database tidak dapat dijangkau.
- Schema tidak memiliki tabel.
- Tabel kosong.
- Search tidak menghasilkan data.
- Tabel tidak memiliki primary key.
- Primary key tidak lengkap.
- Query tidak diizinkan.
- Query timeout.
- Export melebihi batas.
- Error server.

Jangan menampilkan stack trace atau credential database kepada pengguna.

## Struktur project yang disarankan

```text
neonops/
├── main.go
├── go.mod
├── go.sum
├── Dockerfile
├── .env.example
├── plan.md
├── PRD.md
├── TODO.md
├── public/
│   └── manus-routes.json
└── web/
    ├── index.html
    ├── app.js
    ├── styles.css
    └── manus-routes.json
```

Pisahkan helper backend dengan jelas meskipun aplikasi memakai satu binary. Jangan membuat satu file frontend atau backend yang tidak terbaca jika pemisahan sederhana dapat meningkatkan maintainability.

## Testing dan acceptance criteria

Sebelum menyatakan selesai:

1. Jalankan `gofmt -w .`.
2. Jalankan `go test ./...`.
3. Jalankan `go vet ./...`.
4. Jalankan `go build`.
5. Jalankan syntax check JavaScript.
6. Pastikan `/` merespons 200.
7. Pastikan `/livez` merespons 200.
8. Pastikan `/healthz` membedakan database connected, unreachable, dan not configured.
9. Pastikan `/manus-routes.json` merespons JSON route manifest, bukan fallback HTML.
10. Uji query mutation pada SQL console dan pastikan ditolak.
11. Uji identifier berbahaya dan nilai HTML berbahaya untuk memastikan tidak ada SQL injection atau XSS.
12. Uji update/delete dengan composite primary key yang tidak lengkap.
13. Uji update/delete pada tabel tanpa primary key.
14. Uji page number sangat besar untuk memastikan tidak terjadi overflow.
15. Uji export besar dengan batas row/byte.
16. Pastikan `DATABASE_URL` tidak muncul dalam repository, bundle frontend, log, atau response.
17. Pastikan Dockerfile dapat membangun binary dari package root yang benar.
18. Simpan checkpoint Git setelah checks berhasil.
19. Jangan publish public sebelum authentication API tersedia.

## Output yang diminta

Hasil akhir harus mencakup:

- Source code aplikasi lengkap.
- `PRD.md`.
- `plan.md`.
- `TODO.md`.
- `.env.example`.
- Dockerfile production.
- Dokumentasi konfigurasi `DATABASE_URL`.
- Instruksi menjalankan lokal.
- Instruksi deployment.
- Ringkasan endpoint API.
- Bukti hasil test dan build.
- Catatan keamanan dan batasan MVP.

Gunakan bahasa Indonesia untuk dokumentasi dan copy UI. Tulis kode yang rapi, aman, mudah dipelihara, dan jangan menyatakan deployment berhasil sebelum benar-benar memverifikasi health endpoint serta status deployment.
