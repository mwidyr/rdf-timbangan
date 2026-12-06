# Daftar dropdown dari template client

Diekstrak otomatis dari validasi data di `TEMPLATE TIMBANGAN RDF BANTARGEBANG.xlsx`. Ini bahan **seed awal master data**, bukan daftar final: client menyatakan admin boleh menambah dan mengubah master lewat UI.

## Catatan kualitas data (harus dibersihkan saat seed)

- Ejaan ganda untuk entitas yang sama: `TAMAN SARI` / `TAMANSARI`, `PAL MERAH` / `PALMERAH`, `KRAMATJATI`.
- Kolom "Kecamatan" sebenarnya berisi **asal**: kecamatan resmi, TPS 3R, fasilitas (`JRC`, `RDF ROROTAN`, `TB SIMATUPANG`) dan nilai `BLACKLIST`. Master perlu tipe asal (lihat `03-data-model.md`).
- Ada spasi ganda di nama TPS 3R (`TPS 3R  Cakung`) dan spasi di ujung nilai (`GUDANG BARU `). Normalisasi saat seed.
- Pengelompokan wilayah → kecamatan **tidak ada** di dropdown; rekap Excel memuatnya di sheet `summary penerimaan fresh waste`, sudah diekstrak ke `wilayah-kecamatan.md`.

## Penerimaan (sheet `Penerimaan`)

### Kategori (kolom D, `Jenis_Produk`)
8 nilai

1. Fresh Waste
2. TPS 3R
3. Produk
4. Bahan Baku PLTSA
5. Bahan Baku Rorotan
6. Produk Rorotan
7. Residu Rorotan
8. WOOD CHIP (TB SIMATUPANG)

### Tipe mobil (kolom E)
5 nilai

1. COMPACTOR BESAR
2. COMPACTOR KECIL
3. MERCY
4. TYPER KECIL
5. TYPER BESAR

### Wilayah (kolom H)
8 nilai

1. JAKARTA SELATAN
2. JAKARTA TIMUR
3. JAKARTA UTARA
4. JAKARTA BARAT
5. JAKARTA PUSAT
6. UPST
7. KEPULAUAN SERIBU
8. PASAR - JAKARTA BARAT

### Kecamatan / asal (kolom I)
71 nilai

1. JAGAKARSA
2. JATINEGARA
3. KEBAYORAN LAMA
4. MAKASAR
5. CILANDAK
6. CAKUNG
7. KOJA
8. PASAR MINGGU
9. KALIDERES
10. PULOGADUNG
11. TANJUNG PRIOK
12. CIRACAS
13. SENEN
14. PADEMANGAN
15. KEMAYORAN
16. CIPAYUNG
17. DUREN SAWIT
18. PASAR REBO
19. GAMBIR
20. TAMAN SARI
21. KEBAYORAN BARU
22. SETIABUDI
23. KEBON JERUK
24. PSLB 3 JAKARTA BARAT
25. MENTENG
26. KEMBANGAN
27. SAWAH BESAR
28. PAL MERAH
29. CILINCING
30. GROGOL PETAMBURAN
31. TEBET
32. MATRAMAN
33. MAMPANG PRAPATAN
34. PENJARINGAN
35. KELAPA GADING
36. CEMPAKA PUTIH
37. CENGKARENG
38. PANCORAN
39. BLACKLIST
40. TAMBORA
41. TANAH ABANG
42. KRAMATJATI
43. PSLB 3 JAKARTA PUSAT
44. JOHAR BARU
45. PESANGGRAHAN
46. TPS 3R  Bambu Larangan Cengkareng
47. TPS 3R  Meruya Kembangan
48. TPS 3R  Rawasari Cempaka Putih
49. TPS 3R  Cililitan Kr Jati
50. TPS 3R  Siaga Pasar Minggu
51. TPS 3R  Asrama Ciracas
52. TPS 3R  Pondok Kopi Duren Sawit
53. TPS 3R  Pondok Kelapa Duren Sawit
54. TPS 3R  Rawabadak Utara Koja
55. TPS 3R  Sunter Tanjung Priok
56. TPS 3R  Cakung
57. TPS 3R  Rawa Terate Cakung
58. TPS 3R  Semper Barat Cilincing
59. TPS 3R  Moa Penjaringan
60. TPS 3R Setia Budi
61. RDF ROROTAN
62. TPS 3R Tegal Alur Kalideres
63. TPS 3R JOE JAGAKARSA
64. TPS 3R Tanah Sereal
65. TPS 3R Ujung Menteng Cakung
66. TPS 3R Pesanggrahan
67. JRC
68. TPS 3R KOSAMBI CENGKARENG
69. TPS 3R Kepulauan Seribu
70. TPS 3R Ketapang Gambir
71. TB SIMATUPANG

### Keterangan (kolom P) — berisi daftar mirip kategori; client menyatakan kolom ini harus teks bebas, maks. 255 karakter
5 nilai

1. Fresh Waste
2. TPS 3R
3. Produk RDF
4. Bahan Baku PLTSA
5. Residu

### Lokasi tujuan (kolom Q)
7 nilai

1. GUDANG LAMA
2. GUDANG BARU
3. SDB LFW
4. ZONA LANDFILL
5. BUNKER MSW
6. AREA PARKIR ALBERT
7. PLTSA

### Shift (kolom C)
3 nilai

1. Shift 1
2. Shift 2
3. Shift 3

## Hasil Produksi & Pengiriman (sheet `Hasil Produksi & Pengiriman`)

### Kategori (kolom D, `Jenis_Produk`)
32 nilai

1. FINE MSW
2. LFW COARSE
3. RESIDU MSW (INCOMBUST)
4. MANUAL SORTING
5. SUN DRY BAY
6. RESIDU MSW to ZONA LANDFILL
7. RESIDU LFW (INCOMBUST)
8. PRODUCT METSO
9. RESIDU PLTSA
10. RESIDU LFW to ZONA LANDFILL
11. BAHAN BAKU LFW
12. RDF MEDIUM
13. RDF MSW
14. RDF LFW
15. PENGEPOKAN PLTSA
16. PRODUK ROROTAN
17. P11 RDF FINE
18. FINE ROROTAN
19. RESIDU HUMUSOIL
20. WOOD CHIP (BADAN AIR)
21. WOOD CHIP (TB SIMATUPANG)
22. HASIL METSO
23. LFW DUAL PROSES
24. FINE DUAL PROSES
25. Move Material A to B
26. MSW DUAL PROSES
27. RDF COARSE
28. P14 (MIX) RDF FINE
29. MOVE MATERIAL OPEN YARD A TO SDB
30. MOVE MATERIAL SDB TO BUNKER PLTSA
31. RDF FINE
32. MOVE MATERIAL A TO C

### Pengemudi (kolom F)
31 nilai

1. SUKANDRI
2. M SOLEH
3. FEBRIAN
4. WARTA
5. NENDI
6. OLEH SOLEH
7. TUA BUTAR BUTAR
8. BARINGIN SITORUS
9. RIZKI
10. TATANG
11. BOSTEN NAIBAHO
12. YAHYA
13. SURYANA
14. ADE ANDRA DESA
15. RAMLAN HUTAGALUNG
16. ADE FIRMANSYAH
17. SYAMSUDIN
18. ENJOY SITORUS
19. RUDIANSYAH
20. DANIEL LUBIS
21. SUPARMAN
22. AGUS PRIYATNO
23. IRWAN KUSNADI
24. KARYATIM
25. FATKUR ROKHIM
26. FAJAR ASPRIYANTO
27. DZUHRIANSYAH
28. PENDI IRAWAN
29. LAMBOK M S
30. HERI
31. ACHMAD FAJAR SETIAWAN

### Tujuan (kolom G)
16 nilai

1. GUDANG BARU
2. GUDANG LAMA
3. ROROTAN
4. PT. INDOCEMENT TUNGGAL PRAKARSA
5. PT. SOLUSI BANGUN INDONESIA
6. LANDFILL (ZONA)
7. Others
8. SDB LFW
9. AREA PARKIR ALBERT
10. JAKARTA UTARA
11. BUNKER PLTSA
12. CAR WASH
13. WILAYAH UTARA TG PRIOK
14. OPEN YARD D
15. BUNKER MSW
16. PRE TREATMENT PLTSA

### Line (kolom N)
2 nilai

1. LINE A
2. LINE B

### Shift (kolom C)
3 nilai

1. Shift 1
2. Shift 2
3. Shift 3
