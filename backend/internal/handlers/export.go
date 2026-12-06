package handlers

import (
	"net/http"

	"timbangan/internal/httpx"
)

var verificationLabels = map[string]string{"belum_diverifikasi": "Belum diverifikasi", "benar": "Benar", "beda": "Beda"}

func orEmpty(s *string) string { return deref(s, "") }

// Export streams the receipts that match the list filters as Excel (same filters as List).
func (h *ReceiptsHandler) Export(w http.ResponseWriter, r *http.Request) {
	f, err := receiptFilter(r)
	if err != nil {
		writeProblem(w, err)
		return
	}
	var count int
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*) FROM receipts r"+f.where(), f.args...).Scan(&count); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	if !auditExport(r.Context(), w, h.Pool, r, "receipts", count) {
		return
	}
	rows, err := h.Pool.Query(r.Context(), receiptSelect+f.where()+" ORDER BY r.time_in, r.id", f.args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer rows.Close()
	s, err := newSheet("Penerimaan", []string{
		"Tanggal", "Shift", "Kategori", "Tipe Kendaraan", "Plat", "No Pintu", "Wilayah", "Asal",
		"Jam Masuk", "Jam Keluar", "Durasi (menit)", "Berat Masuk (kg)", "Berat Keluar (kg)", "Netto (kg)", "Netto (ton)",
		"Keterangan", "Lokasi Tujuan", "Petugas Masuk", "Petugas Keluar", "Verifikasi",
	}, []float64{12, 7, 20, 18, 14, 10, 18, 22, 19, 19, 10, 14, 14, 12, 12, 30, 18, 16, 16, 18})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer s.close()
	for rows.Next() {
		d, err := scanReceipt(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return
		}
		date, _ := parseDate(d.TxDate)
		if err := s.add(xDate(date), d.Shift, d.Category, orEmpty(d.VehicleType), d.PlateNo, d.DoorNo, orEmpty(d.Region), orEmpty(d.Origin),
			xDateTime(d.TimeIn), xDateTime(d.TimeOut), d.DurationMin, xKg(d.WeightInKg), xKg(d.WeightOutKg), xKg(d.NetKg), xTon(float64(d.NetKg)/1000),
			d.Note, orEmpty(d.Location), d.OperatorIn, d.OperatorOut, verificationLabels[d.VerificationStatus]); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return
		}
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	_ = s.send(w, "penerimaan-"+exportStamp(r, h.Now)+".xlsx")
}

// Export streams production results and deliveries (kind=production|delivery narrows it).
func (h *OutputsHandler) Export(w http.ResponseWriter, r *http.Request) {
	f, err := outputFilter(r)
	if err != nil {
		writeProblem(w, err)
		return
	}
	var count int
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*) FROM outputs x JOIN locations l ON l.id = x.location_id"+f.where(), f.args...).Scan(&count); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	if !auditExport(r.Context(), w, h.Pool, r, "outputs", count) {
		return
	}
	rows, err := h.Pool.Query(r.Context(), outputSelect+f.where()+" ORDER BY x.time_in, x.id", f.args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer rows.Close()
	s, err := newSheet("Hasil Produksi & Pengiriman", []string{
		"Tanggal", "Shift", "Jenis", "Kategori", "Alur", "Plat", "Pengemudi", "Tujuan", "Line",
		"Jam Masuk", "Jam Keluar", "Durasi (menit)", "Berat Masuk (kg)", "Berat Keluar (kg)", "Netto (kg)", "Netto (ton)",
		"No Struk", "Nama Ekspenditur", "Keterangan", "Petugas Masuk", "Petugas Keluar", "Verifikasi",
	}, []float64{12, 7, 12, 22, 14, 14, 18, 22, 8, 19, 19, 10, 14, 14, 12, 12, 14, 20, 30, 16, 16, 18})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer s.close()
	kinds := map[string]string{"production": "Produksi", "delivery": "Pengiriman"}
	for rows.Next() {
		d, err := scanOutput(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return
		}
		date, _ := parseDate(d.TxDate)
		if err := s.add(xDate(date), d.Shift, kinds[d.Kind], d.Category, d.Flow, d.PlateNo, orEmpty(d.Driver), d.Location, orEmpty(d.Line),
			xDateTime(d.TimeIn), xDateTime(d.TimeOut), d.DurationMin, xKg(d.WeightInKg), xKg(d.WeightOutKg), xKg(d.NetKg), xTon(float64(d.NetKg)/1000),
			d.ReceiptNo, d.ShipperName, d.Note, d.OperatorIn, d.OperatorOut, verificationLabels[d.VerificationStatus]); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return
		}
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	name := "hasil-produksi-pengiriman"
	switch r.URL.Query().Get("kind") {
	case "production":
		name = "produksi"
	case "delivery":
		name = "pengiriman"
	}
	_ = s.send(w, name+"-"+exportStamp(r, h.Now)+".xlsx")
}
