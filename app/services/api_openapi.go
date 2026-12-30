package services

import (
	"github.com/maulanashalihin/laju-go/app/models"
)

type apiObj = map[string]any

func apiSkemaKolom(c APIKolomInfo) apiObj {
	out := apiObj{"type": []string{"string", "null"}}
	switch c.Tipe {
	case apiBilangan:
		out["type"] = []string{"integer", "null"}
	case apiDesimal:
		out["type"] = []string{"number", "null"}
	case apiTanggal:
		out["format"] = "date"
	case apiWaktu:
		out["format"] = "date-time"
	}
	if c.Rujuk != "" {
		out["description"] = "Merujuk " + c.Rujuk
	}
	return out
}

func apiParam(nama, di, ket string, skema apiObj) apiObj {
	return apiObj{"name": nama, "in": di, "description": ket, "required": di == "path", "schema": skema}
}

func apiJawaban(skema apiObj) apiObj {
	galat := func(ket string) apiObj {
		return apiObj{"description": ket, "content": apiObj{"application/json": apiObj{"schema": apiObj{"$ref": "#/components/schemas/Galat"}}}}
	}
	return apiObj{
		"200": apiObj{"description": "Berhasil", "content": apiObj{"application/json": apiObj{"schema": skema}}},
		"400": galat("Parameter salah"), "401": galat("Kunci tidak valid"), "403": galat("Kunci tidak punya izin"),
		"404": galat("Tidak ditemukan"), "429": galat("Terlalu banyak permintaan; tunggu sesuai header Retry-After"),
	}
}

// OpenAPI returns the contract of everything this key can read.
func (s *APIDataService) OpenAPI(k models.APIKunci, baseURL string) map[string]any {
	teks, angka := apiObj{"type": "string"}, apiObj{"type": "integer"}
	batas := apiParam("batas", "query", "Jumlah baris per halaman", apiObj{"type": "integer", "default": apiBatasBawaan, "maximum": apiBatasMaks, "minimum": 1})
	skema := apiObj{
		"Galat": apiObj{"type": "object", "properties": apiObj{"error": teks, "pesan": teks}},
		"Perubahan": apiObj{"type": "object", "properties": apiObj{
			"kursor": angka, "sumber": teks, "id": teks, "aksi": apiObj{"type": "string", "enum": []string{"dibuat", "diubah", "dihapus"}},
			"waktu": apiObj{"type": "string", "format": "date-time"}, "data": apiObj{"type": "object", "description": "Isi baris sekarang; tidak ada bila dihapus"},
		}},
	}
	jalur := apiObj{
		"/api/v1":        apiObj{"get": apiObj{"operationId": "info", "summary": "Kunci ini dan izinnya", "tags": []string{"umum"}, "responses": apiJawaban(apiObj{"type": "object"})}},
		"/api/v1/sumber": apiObj{"get": apiObj{"operationId": "sumber", "summary": "Sumber data dan kolomnya", "tags": []string{"umum"}, "responses": apiJawaban(apiObj{"type": "object"})}},
		"/api/v1/perubahan": apiObj{"get": apiObj{"operationId": "perubahan", "summary": "Baris yang dibuat, diubah, atau dihapus setelah sebuah kursor", "tags": []string{"umum"},
			"parameters": []apiObj{apiParam("setelah", "query", "Kursor terakhir yang sudah diproses", angka), batas,
				apiParam("sumber", "query", "Nama sumber, dipisah koma. Kosong = semua", teks), apiParam("sertakan_data", "query", "0 = tanpa isi baris", apiObj{"type": "integer", "enum": []int{0, 1}})},
			"responses": apiJawaban(apiObj{"type": "object", "properties": apiObj{"data": apiObj{"type": "array", "items": apiObj{"$ref": "#/components/schemas/Perubahan"}},
				"kursor": angka, "masih_ada": apiObj{"type": "boolean"}, "versi_katalog": teks}})}},
	}
	for _, x := range s.Sumber(k) {
		kolom := apiObj{"_id": apiObj{"type": "string", "description": "Kunci baris, sama dengan id di /perubahan"}}
		param := []apiObj{batas, apiParam("setelah", "query", "setelah_berikutnya dari halaman sebelumnya", teks),
			apiParam("urut", "query", "naik (bawaan) atau turun menurut kunci utama", apiObj{"type": "string", "enum": []string{"naik", "turun"}}),
			apiParam("kolom", "query", "Hanya kolom ini, dipisah koma", teks)}
		for _, c := range x.Kolom {
			kolom[c.Nama] = apiSkemaKolom(c)
			param = append(param, apiParam(c.Nama, "query", "Saring nilai yang sama persis. Tambahkan .min atau .maks untuk rentang", teks))
		}
		skema[x.Nama] = apiObj{"type": "object", "description": x.Keterangan, "properties": kolom}
		ref, tag := apiObj{"$ref": "#/components/schemas/" + x.Nama}, []string{x.Kelompok}
		jalur["/api/v1/data/"+x.Nama] = apiObj{"get": apiObj{"operationId": "daftar_" + x.Nama, "summary": x.Keterangan, "tags": tag, "parameters": param,
			"responses": apiJawaban(apiObj{"type": "object", "properties": apiObj{"data": apiObj{"type": "array", "items": ref},
				"setelah_berikutnya": apiObj{"type": []string{"string", "null"}}, "kursor_perubahan": angka}})}}
		jalur["/api/v1/data/"+x.Nama+"/{id}"] = apiObj{"get": apiObj{"operationId": "satu_" + x.Nama, "summary": "Satu baris " + x.Nama, "tags": tag,
			"parameters": []apiObj{apiParam("id", "path", "Nilai _id", teks)}, "responses": apiJawaban(apiObj{"type": "object", "properties": apiObj{"data": ref}})}}
	}
	for _, l := range s.DaftarLaporan(k) {
		param := []apiObj{}
		for nama, p := range l.Parameter {
			ket, _ := p.(map[string]any)["description"].(string)
			param = append(param, apiParam(nama, "query", ket, p.(map[string]any)))
		}
		jalur["/api/v1/laporan/"+l.Nama] = apiObj{"get": apiObj{"operationId": "laporan_" + l.Nama, "summary": l.Judul, "description": l.Keterangan, "tags": []string{"laporan"},
			"parameters": param, "responses": apiJawaban(apiObj{"type": "object", "properties": apiObj{"data": apiObj{"type": "object"}}})}}
	}
	return apiObj{
		"openapi":  "3.1.0",
		"info":     apiObj{"title": "API Dashboard Ruang Sanad", "version": "1-" + s.versi, "description": "Baca saja. Semua waktu UTC; tanggal tanpa jam memakai hari WIB."},
		"servers":  []apiObj{{"url": baseURL}},
		"security": []apiObj{{"kunci": []string{}}},
		"paths":    jalur,
		"components": apiObj{"schemas": skema, "securitySchemes": apiObj{
			"kunci": apiObj{"type": "http", "scheme": "bearer", "description": "Kunci dari halaman Integrasi API, diawali " + APIKunciPrefix}}},
	}
}
