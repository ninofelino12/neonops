Product Requirements Document (PRD)

# NeonOps — Neon Data Management

| | |
|---|---|
| **Versi** | 1.0 |
| **Status** | MVP |
| **Tanggal** | 29 November 2026 |
| **Pemilik produk** | Tim pengelola database / engineering |
| **Platform** | Web application |
| **Deployment** | Container |
| **Database target** | PostgreSQL pada Neon |

---

## 1. Ringkasan Produk

NeonOps adalah command center berbasis web untuk membantu engineer dan operator menginspeksi serta mengelola data PostgreSQL yang berjalan di Neon. Aplikasi menyediakan satu antarmuka terpusat untuk melihat status koneksi, menjelajahi schema dan tabel, membaca serta mengubah baris data, menjalankan query SQL read-only, dan mengekspor data ke CSV.

Produk ini ditujukan sebagai alat operasional internal yang ringan, cepat, dan aman. Koneksi database dilakukan melalui environment secret `DATABASE_URL`; connection string tidak pernah dikirim ke browser atau ditanam di source code.

## 2. Masalah yang Ingin Diselesaikan

Tim engineering sering membutuhkan akses cepat untuk memeriksa database Neon tanpa harus berganti-ganti antara Neon Console, terminal, client SQL, dan script sementara. Proses tersebut menimbulkan beberapa masalah:

- **Fragmentasi tool**: Database inspection tersebar di beberapa tool yang tidak terintegrasi.
- **Context switching**: Tibat switch dari Neon Console ke psql ke script Python untuk task sederhana.
- **Missing audit trail**: Tidak ada pencatatan siapa yang melakukan perubahan apa.
- **Safety risk**: Query manual di terminal rentan human error tanpa guard READ ONLY.

## 3. Value Proposition

- Satu tab browser untuk semua operasi database harian.
- Guard READ ONLY bawaan untuk query console.
- Audit log untuk setiap mutation.
- Export CSV cepat dengan proper escaping.
- Offline-friendly: aplikasi tetap usable dalam bentuk shell saat database tidak tersedia.

## 4. Fitur Utama

### 4.1 Connection Health
- Status koneksi database real-time.
- Hero message: "Know your data. Move with confidence."
- Metric cards: Connection, Schemas, Tables, Estimated rows.
- Health check timestamp.

### 4.2 Schema & Table Catalog
- Schema selector (non-system schema).
- Table list dengan metadata: kolom count, primary key, estimasi rows, ukuran.
- Quick actions: browse, query, export.

### 4.3 Row Browser & Editor
- Paginated row display dengan search dan filter.
- Row insert/update modal dengan metadata kolom lengkap.
- Delete dengan konfirmasi eksplisit.
- Toast notification untuk setiap aksi.

### 4.4 Query Console (Read-Only)
- Monospace editor.
- Contoh query awal.
- Run dengan Ctrl/Cmd+Enter.
- Status: Ready / Running / Complete / Error.
- Guard: hanya SELECT, WITH (read-only), EXPLAIN.
- READ ONLY transaction.
- Row size limit.

### 4.5 CSV Export
- Header sesuai kolom.
- Proper escaping (koma, kutip, CR, LF).
- Safe filename dari schema+table.
- Row/byte limit.

## 5. Endpoint API

| Method | Endpoint | Fungsi |
|---|---|---|
| GET | `/livez` | Liveness proses, selalu 200 |
| GET | `/healthz` | Status koneksi database |
| GET | `/api/overview` | Versi PostgreSQL dan metrics |
| GET | `/api/schemas` | Daftar schema non-system |
| GET | `/api/tables?schema=...` | Daftar base table |
| GET | `/api/table?schema=...&table=...` | Metadata kolom dan PK |
| GET | `/api/rows?...` | Rows dengan pagination, search, filter |
| POST | `/api/rows` | Insert row |
| PUT | `/api/rows` | Update row berdasarkan PK |
| DELETE | `/api/rows` | Delete row berdasarkan PK |
| GET | `/api/export?...` | Export tabel ke CSV |
| POST | `/api/query` | Query read-only |

Response JSON konsisten:
```json
{ "error": "human-readable error message" }
```

Header `X-Request-ID` pada semua response.

## 6. Gaya Visual

**Midnight Observatory / Signal Control Room:**

- Background graphite/navy gelap.
- Signature color lime signal `#c8f169`.
- Cyan untuk informasi teknis.
- Amber untuk warning.
- Red untuk error / destructive action.
- Panel dengan border tipis, grid koordinat halus.
- Font system fallback; heading geometric sans; data/SQL monospace.
- Animasi 160–220ms. Pulse hanya untuk status koneksi.

## 7. Struktur Halaman

### Sidebar
- Wordmark `NEONOPS`.
- Subtitle `DATA COMMAND CENTER`.
- Status koneksi aktif.
- Label `POSTGRESQL / HEALTHY` jika connected.
- Navigasi: Overview, Tables, Query console.
- Footer identitas workspace.

### Header
- Breadcrumb workspace.
- Judul halaman aktif.
- Tombol refresh.
- Tombol buka SQL console.

### Overview
- Hero message.
- Metric cards.
- Health check time.
- Tabel list pada schema aktif.
- Quick actions.
- Info bahwa connection string hanya di server.
- Offline state: shell dashboard dengan pesan konfigurasi `DATABASE_URL`.

### Table Browser
- Schema selector.
- Nama tabel aktif.
- Informasi schema, kolom count, primary key.
- Column chips (nama + tipe).
- Search input.
- Filter per kolom.
- Refresh, New row, Export CSV.
- Tabel data dengan header sticky.
- Pagination, total rows.
- Empty state, error state.

### Row Editor (Modal)
- Nama kolom, tipe data, PK status, nullable, default value.
- Update: PK disabled.
- Insert: field kosong dengan DB default tidak dikirim.
- Nilai kosong vs string kosong valid dibedakan.
- Delete: konfirmasi eksplisit.
- Toast setelah insert/update/delete/error.

### Query Console
- Monospace textarea.
- Contoh query `information_schema.tables`.
- Run, Clear, Ctrl/Cmd+Enter.
- Status Ready/Running/Complete/Error.
- Result set table.
- Row count.
- Hint: read-only dan dibatasi.

## 8. CSV Export

- Header sesuai nama kolom.
- Escape: koma, kutip, CR, LF.
- Filename aman dari schema dan table name.
- Context cancellation.
- Batas ukuran/row untuk mencegah export tidak terbatas.

## 9. SQL Safety

- Guard berlapis:
  1. Tolak query kosong.
  2. Tolak multi-statement.
  3. Batasi panjang query.
  4. Jalankan dalam transaksi READ ONLY.
  5. Tolak mutation (INSERT, UPDATE, DELETE, DROP, ALTER, TRUNCATE, data-modifying CTE).
  6. Batas row/result size.
  7. Jangan hanya bergantung validasi prefix string.

- Gunakan `information_schema` untuk metadata.
- Validasi identifier dengan allowlist karakter.
- Quote identifier dengan helper aman.
- Parameter query untuk nilai user.
- Jangan string concatenation untuk SQL value.
- Mutation hanya pada tabel dengan PK.
- Composite PK: wajibkan seluruh komponen.
- Update/delete tidak boleh affect >1 row.
- Tolak kolom tidak dikenal.
- Tolak perubahan PK pada editor MVP.

## 10. Security

- HTML escape semua output database.
- Jangan `innerHTML` untuk data eksternal.
- Validasi attribute context dan text context.
- Jangan kembalikan secret database di error.
- Middleware authentication sebelum public deployment.
- Authorization berbasis role: viewer (read+export), editor (+insert/update), admin (+delete+query console).
- CSRF protection untuk mutation.
- Rate limit untuk SQL console dan export.
- Audit log untuk semua insert/update/delete/query.
- Secure, HttpOnly, SameSite cookie untuk session.
- CORS restrictive.

Jika auth belum diimplementasi, tandai sebagai internal-only.

## 11. Error State Wajib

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

Jangan tampilkan stack trace atau credential.

## 12. Testing & Acceptance Criteria

1. `gofmt -w .`
2. `go test ./...`
3. `go vet ./...`
4. `go build`
5. Syntax check JavaScript.
6. `/` merespons 200.
7. `/livez` merespons 200.
8. `/healthz` membedakan connected, unreachable, not configured.
9. `/manus-routes.json` merespons JSON route manifest.
10. Uji query mutation pada SQL console: ditolak.
11. Uji identifier berbahaya dan nilai HTML berbahaya: tidak ada SQL injection/XSS.
12. Uji update/delete dengan composite PK tidak lengkap.
13. Uji update/delete pada tabel tanpa PK.
14. Uji page number besar: tidak overflow.
15. Uji export besar dengan batas row/byte.
16. `DATABASE_URL` tidak muncul di repo, bundle, log, response.
17. Dockerfile dapat build dari package root.
18. Simpan checkpoint Git setelah checks berhasil.
19. Jangan publish public sebelum auth tersedia.

## 13. Dokumentasi Wajib

- Source code lengkap.
- PRD.md.
- plan.md.
- TODO.md.
- .env.example.
- Dockerfile production.
- Dokumentasi konfigurasi `DATABASE_URL`.
- Instruksi menjalankan lokal.
- Instruksi deployment.
- Ringkasan endpoint API.
- Bukti hasil test dan build.
- Catatan keamanan dan batasan MVP.

Gunakan bahasa Indonesia untuk dokumentasi dan copy UI.