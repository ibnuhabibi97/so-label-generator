# Excel to PDF Label Generator

CLI Go untuk membaca order dari Excel dan membuat satu label thermal 10 × 15 cm
untuk setiap karton.

## Penggunaan

Tempatkan workbook di `storage/input/rekap.xlsx`, lalu jalankan:

```bash
go run ./cmd/app
```

Secara default, PDF disimpan ke `storage/output/labels.pdf`. Lokasi input dan
output dapat diubah:

```bash
go run ./cmd/app -input rekap.xlsx -output hasil/labels.pdf
```

## Header Excel

Baris pertama worksheet pertama harus berisi header berikut dengan kapitalisasi
yang sama persis:

```text
entitas | no_so | tgl_so | NAMA OUTLET | PRODUK | PACK/CTN | QTY KIRIM | QTY CTN
```

Kolom boleh berada dalam urutan berbeda. Baris order kosong dan baris dengan
`QTY KIRIM` bernilai nol akan dilewati.

## Isi label

- `entitas`: Ship Origin.
- `tgl_so`: tanggal.
- `NAMA OUTLET`: tujuan (DEST).
- `no_so`: nomor PO dan nilai barcode Code 128.
- `QTY CTN`: jumlah label yang dibuat; label untuk tiap karton diberi nomor
  `1/N`, `2/N`, dan seterusnya.
- `PRODUK` dan `QTY KIRIM`: nama produk dan kuantitas pada label.
