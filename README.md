# Excel to PDF Label Generator

Aplikasi lokal untuk membaca order dari Excel dan membuat label ukuran A4 portrait untuk setiap karton. Jalankan sebagai web server lokal, unggah workbook lewat browser, pantau progres, dan unduh semua chunk PDF sebagai satu ZIP.

## Penggunaan

Jalankan server lokal:

```bash
go run ./cmd/app
```

Buka `http://127.0.0.1:8080` di browser (akan dicoba dibuka otomatis). Jika browser tidak tersedia, server tetap berjalan dan URL dicetak di terminal.

Override port (tetap hanya 127.0.0.1):

```bash
go run ./cmd/app -port 8081
```

Alur di browser:

1. Pilih file `.xlsx` dan klik Unggah & Proses.
2. Lihat progres upload, lalu indikator proses dengan fase, jumlah batch order selesai, dan chunk PDF selesai (tanpa persentase).
3. Saat selesai, unduh ZIP berisi semua chunk PDF. Tombol submit nonaktif selama job berjalan. Pesan error ditampilkan dalam bahasa Indonesia.

Job disimpan sementara di direktori temporer per job. File job dihapus setelah unduhan berhasil atau setelah 30 menit dalam status terminal (complete/failed). Download yang sedang berlangsung tidak akan dihapus oleh pembersihan kedaluwarsa.

Output ZIP berisi file seperti `labels-<id>-000001.pdf` — setiap file adalah chunk PDF A4 portrait, chunk tidak digabung, dibatasi 1000 halaman per chunk (default `chunk-rows=1000`, `chunk-pages=1000` di `processor.go`).

## Header Excel

Baris pertama worksheet pertama harus berisi header berikut dengan kapitalisasi yang sama persis:

```text
entitas | no_so | tgl_so | NAMA OUTLET | PRODUK | PACK/CTN | QTY KIRIM | QTY CTN
```

Kolom boleh berada dalam urutan berbeda. Baris order kosong dan baris dengan `QTY KIRIM` bernilai nol akan dilewati.

## Isi label

- `entitas`: Ship Origin.
- `tgl_so`: tanggal yang dicetak dengan format `dd/mm/yyyy`. Nilai tanggal Excel yang tersimpan sebagai serial angka (termasuk format General) dikonversi mengikuti date system workbook.
- `NAMA OUTLET`: tujuan (DEST).
- `no_so`: nomor PO dan nilai barcode Code 128.
- `QTY CTN`: jumlah label yang dibuat; label untuk tiap karton diberi nomor `1/N`, `2/N`, dan seterusnya.
- `PRODUK` dan `QTY KIRIM`: nama produk dan kuantitas pada label.
