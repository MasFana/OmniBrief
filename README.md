# 📋 OmniBrief — Daily Content Summarizer

OmniBrief adalah aplikasi **TUI (Terminal User Interface)** berbasis Go yang dirancang buat scrape konten web (seperti RSS/Atom feed), lalu merangkumnya secara otomatis pakai model **Gemini 3.1 Flash-Lite** langsung di dalam terminal kamu. 

Hasil rangkumannya di-stream secara real-time dan di-render cantik dalam format Markdown.

```text
┌──────────────────────────────────────────────┐
│  📋 OmniBrief — Peringkas Konten Harian      │
│                                              │
│  Pilih endpoint untuk di-scrape              │
│  ┌────────────────────────────────────────┐  │
│  │ [✓] Hacker News (news.ycombinator.com) │  │
│  │ [✓] Go Blog (go.dev)                   │  │
│  │ [✓] Ars Technica (arstechnica.com)     │  │
│  └────────────────────────────────────────┘  │
│  ↑/↓ navigasi  space toggle  enter mulai  q quit│
└──────────────────────────────────────────────┘
```

---

## ✨ Fitur Utama

- **TUI Interaktif**: Navigasi list yang responsif didukung oleh framework `bubbletea` dan styling `lipgloss`. Kamu bisa tambah (`a`) atau hapus (`d`) endpoint langsung dari dalam aplikasi.
- **Concurrent Scraping**: Proses penarikan data dari banyak website sekaligus lewat Go goroutine, lengkap dengan mekanisme **exponential backoff retry** (maksimal 3x percobaan) biar proses scrape lebih tangguh kalau jaringan lagi gak stabil.
- **Smart HTML Stripper**: Pembersih HTML menggunakan parser pohon dokumen (`golang.org/x/net/html`) yang secara cerdas membuang elemen sampah seperti `<script>`, `<style>`, `<iframe>`, dan `<svg>` sebelum dikirim ke AI.
- **Real-time Streaming**: Rangkuman dari Gemini API di-stream kata demi kata, jadi kamu gak perlu nunggu seluruh proses selesai buat mulai membaca.
- **Ekspor Cepat**: Tekan tombol `s` di layar ringkasan untuk mengekspor hasil rangkuman menjadi file `.md` di Desktop kamu lengkap dengan penanda waktu (*timestamp*).

---

## 🛠️ Persiapan Sebelum Memulai

Pastikan sistem kamu sudah siap dengan beberapa hal berikut:
1. **Go 1.23+** terpasang di sistem (`go version`).
2. **Gemini API Key** yang bisa kamu dapatkan gratis di [Google AI Studio](https://aistudio.google.com/apikey).
3. Terminal Windows yang mendukung ANSI (sangat direkomendasikan memakai **Windows Terminal**, **PowerShell 7+**, atau **ConEmu**).

---

## 🚀 Cara Build & Run

### 1. Masuk ke direktori projek
Buka terminal kamu dan masuk ke folder source code OmniBrief:
```powershell
cd C:\Users\Advan\Documents\Git\vibeCoding\CLINE\DEEPSEEK
```

### 2. Unduh dependencies
Gunakan perintah berikut untuk mengunduh library yang dibutuhkan:
```powershell
set GOTOOLCHAIN=local
go mod download
```
*(Catatan: Penggunaan `GOTOOLCHAIN=local` mencegah Go mengunduh otomatis toolchain versi terbaru karena projek ini menargetkan versi lokal).*

### 3. Kompilasi projek
Kompilasi kode program menjadi file executable (`.exe`):
```powershell
set GOTOOLCHAIN=local
go build -o omnibrief.exe .
```
Langkah ini menghasilkan static binary bernama `omnibrief.exe` dengan ukuran sekitar ~30 MB.

### 4. Verifikasi (Opsional)
Jalankan pengecekan statis pada kode program untuk memastikan tidak ada eror:
```powershell
set GOTOOLCHAIN=local
go vet
```

---

## ⚙️ Konfigurasi & API Key

Saat pertama kali dijalankan, OmniBrief otomatis membuat file konfigurasi di direktori user kamu:  
`~/.config/omnibrief/config.yaml`

Isi file konfigurasi standarnya:
```yaml
endpoints:
  # Developer & Hacker Communities
  - https://news.ycombinator.com/rss
  - http://rss.slashdot.org/Slashdot/slashdotMain
  - https://dev.to/feed

  # Major Tech & Startup Publications
  - https://techcrunch.com/feed/
  - https://feeds.arstechnica.com/arstechnica/index
  - https://venturebeat.com/feed/
  - https://www.theverge.com/rss/tech/index.xml
  - https://www.engadget.com/rss.xml
  - https://www.wired.com/feed/rss

  # Software Architecture & Enterprise
  - https://feed.infoq.com/
  - https://www.zdnet.com/news/rss.xml

  # Web3 & Decentralized Tech
  - https://cointelegraph.com/rss

api_key: ""
model: "gemini-3.1-flash-lite"
max_body_bytes: 2097152
```

### Menyetel API Key Gemini

Ada dua cara untuk memasang API Key kamu:

#### Cara A — Environment Variable (Paling Direkomendasikan)
Setel env variable langsung sebelum menjalankan aplikasi:
```powershell
set GEMINI_API_KEY=AIzaSyYourGeminiKeyHere...
.\omnibrief.exe
```

#### Cara B — Menulis di File Konfigurasi
Buka file `~/.config/omnibrief/config.yaml` dan isi bagian `api_key`:
```yaml
api_key: "AIzaSyYourGeminiKeyHere..."
```
*Catatan: Environment variable memiliki prioritas lebih tinggi dibanding nilai yang ditulis di dalam file config.yaml.*

---

## 🗺️ Diagram Alur & Arsitektur TUI

Aplikasi ini menggunakan paradigma Elm Architecture (Model-Update-View) dengan alur perpindahan status (*state machine*) sebagai berikut:

```mermaid
stateDiagram-v2
    StateSelecting --> StateScraping : Enter (Mulai Scraping)
    StateSelecting --> StateAddingEndpoint : Tombol 'a' (Tambah Endpoint)
    StateAddingEndpoint --> StateSelecting : Enter (Simpan) / Esc (Batal)
    
    StateScraping --> StateSelecting : Eror Scraping / Tombol 'q'
    StateScraping --> StateThinking : HTTP Selesai (Semua data diambil)
    
    StateThinking --> StateSelecting : Eror API / Tombol 'q'
    StateThinking --> StateViewing : Gemini Selesai Streaming
    
    StateViewing --> StateSelecting : Tombol 'r' / Esc (Ulangi dari Awal)
    StateViewing --> StateViewing : Tombol 's' (Ekspor Ringkasan)
```

---

## ⌨️ Panduan Pengoperasian & Pintasan Tombol

### 1. Layar Pemilihan (`StateSelecting`)
Pada layar ini, kamu memilih endpoint mana saja yang ingin dirangkum.

| Tombol | Fungsi |
| :--- | :--- |
| `↑` / `↓` | Navigasi naik-turun daftar website |
| `Spasi` | Centang / hapus centang endpoint terpilih |
| `a` | Tambah URL endpoint baru (otomatis disimpan ke `config.yaml`) |
| `d` / `Delete` | Hapus endpoint dari daftar (otomatis disimpan ke `config.yaml`) |
| `Enter` | Mulai scraping semua website yang dicentang |
| `?` | Buka/tutup overlay panduan bantuan |
| `q` / `Ctrl+C` | Keluar dari aplikasi |

### 2. Layar Scraping (`StateScraping`)
Aplikasi mengunduh konten dari endpoint terpilih secara paralel. Layar ini menampilkan progress berjalan seperti:  
`✓ Diambil 2/3 — go.dev`

### 3. Layar Berpikir (`StateThinking`)
Mengirimkan teks bersih hasil scraping ke Gemini API menggunakan model `gemini-3.1-flash-lite`. Instruksi sistem (*system prompt*) meminta asisten merangkum berita ke dalam **Bahasa Indonesia** yang padat, rapi, dan memakai poin-poin.

### 4. Layar Ringkasan (`StateViewing`)
Menampilkan hasil rangkuman berformat Markdown yang sudah di-render apik menggunakan Glamour (gaya tampilan gelap/`dark`).

| Tombol | Fungsi |
| :--- | :--- |
| `↑` / `↓` | Gulir teks ringkasan per baris |
| `PgUp` / `PgDn` | Gulir teks ringkasan per halaman |
| `g` / `G` | Lompat ke bagian paling atas / paling bawah |
| `s` | Ekspor hasil rangkuman sebagai file `.md` ke Desktop |
| `r` / `Esc` | Kembali ke layar pemilihan endpoint (mengosongkan data lama) |
| `q` / `Ctrl+C` | Keluar dari aplikasi |

---

## 📂 Struktur File Projek

- [main.go](file:///c:/Users/Advan/Documents/Git/vibeCoding/CLINE/DEEPSEEK/main.go) — Titik masuk program, memuat konfigurasi awal, dan menjalankan TUI.
- [tui.go](file:///c:/Users/Advan/Documents/Git/vibeCoding/CLINE/DEEPSEEK/tui.go) — Berisi model, pemutakhiran status (*Update*), dan tampilan (*View*) Bubble Tea.
- [api.go](file:///c:/Users/Advan/Documents/Git/vibeCoding/CLINE/DEEPSEEK/api.go) — Menangani scraping HTTP concurrently dan interaksi streaming dengan Gemini API.
- [config.go](file:///c:/Users/Advan/Documents/Git/vibeCoding/CLINE/DEEPSEEK/config.go) — Mengatur load/save konfigurasi menggunakan library Viper.
- [export.go](file:///c:/Users/Advan/Documents/Git/vibeCoding/CLINE/DEEPSEEK/export.go) — Mengurus ekspor file rangkuman ke direktori Desktop atau Home user.
- [styles.go](file:///c:/Users/Advan/Documents/Git/vibeCoding/CLINE/DEEPSEEK/styles.go) — Kumpulan variabel warna dan dekorasi tampilan berbasis Lip Gloss.

---

## 🔍 Solusi Masalah (Troubleshooting)

| Masalah | Penyebab Umum | Solusi Praktis |
| :--- | :--- | :--- |
| **Eror: `GEMINI_API_KEY belum diatur`** | Kunci API belum dipasang di sistem. | Set env var `GEMINI_API_KEY` atau isi baris `api_key` di file `config.yaml`. |
| **Eror pada client / API GenAI** | API Key salah, masa aktif habis, atau masalah kuota. | Cek status kunci kamu di Google AI Studio. |
| **Proses Scrape Timeout** | Situs tujuan down atau jaringan internet lambat. | Pastikan internet kamu lancar. Setiap endpoint diberi batas waktu unduh 15 detik. |
| **Tampilan Eror Berantakan / Blank** | Terminal tidak mendukung warna/ANSI. | Gunakan Windows Terminal atau jalankan lewat PowerShell 7+. |
| **Go compiler nyangkut / download lama** | Go mencoba mencari toolchain yang tidak terpasang. | Tambahkan prefiks `set GOTOOLCHAIN=local` di depan perintah build. |
