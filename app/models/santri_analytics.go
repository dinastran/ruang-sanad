package models

type SantriAnalyticsFilters struct {
	DateFrom              string `json:"date_from"`
	DateTo                string `json:"date_to"`
	AngkatanPendaftaran   string `json:"angkatan_pendaftaran"`
	AngkatanKelas         string `json:"angkatan_kelas"`
	Level                 string `json:"level"`
	Tipe                  string `json:"tipe"`
	SegmentAgeBucket      string `json:"segment_age_bucket"`
	SegmentGender         string `json:"segment_gender"`
	SegmentDomisili       string `json:"segment_domisili"`
	SegmentStatus         string `json:"segment_status"`
	SegmentRegistrationMo string `json:"segment_registration_month"`
	Page                  int64  `json:"page"`
	Limit                 int64  `json:"limit"`
	// Periode is a preset (today, yesterday, 7d, 14d, 30d, this_month,
	// month, custom, all). It drives the flow (daftar baru & off) only;
	// the population composition is always "now". DateFrom/DateTo hold the
	// resolved WIB range ("" = no bound); Bulan is YYYY-MM for "month".
	Periode string `json:"periode"`
	Bulan   string `json:"bulan"`
	// Santri off list: status (cuti/nonaktif/tidak_lanjut, "" = all three),
	// month of going off (YYYY-MM, or "tanpa" = date not recorded), page.
	OffStatus string `json:"off_status"`
	OffBulan  string `json:"off_bulan"`
	OffPage   int64  `json:"off_page"`
}

type SantriAnalyticsPeriod struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	From   string `json:"from"`
	To     string `json:"to"`
	Bucket string `json:"bucket"` // day | month
	// Previous range of the same length, for deltas ("" when periode=all).
	PrevFrom string `json:"prev_from"`
	PrevTo   string `json:"prev_to"`
}

// SantriAnalyticsFlowPoint is one day/month: new registrations and santri
// who went off (still off today) on that day/month.
type SantriAnalyticsFlowPoint struct {
	Key         string `json:"key"`
	Masuk       int64  `json:"masuk"`
	Cuti        int64  `json:"cuti"`
	Nonaktif    int64  `json:"nonaktif"`
	TidakLanjut int64  `json:"tidak_lanjut"`
}

type SantriAnalyticsFlowSummary struct {
	Masuk       int64 `json:"masuk"`
	Cuti        int64 `json:"cuti"`
	Nonaktif    int64 `json:"nonaktif"`
	TidakLanjut int64 `json:"tidak_lanjut"`
}

type SantriAnalyticsOffCounts struct {
	Total        int64 `json:"total"`
	Cuti         int64 `json:"cuti"`
	Nonaktif     int64 `json:"nonaktif"`
	TidakLanjut  int64 `json:"tidak_lanjut"`
	TanpaTanggal int64 `json:"tanpa_tanggal"`
}

type SantriAnalyticsOffRow struct {
	ID            int64  `json:"id"`
	IDMahasantri  string `json:"id_mahasantri"`
	Nama          string `json:"nama"`
	Status        string `json:"status"`
	Alasan        string `json:"alasan"`
	TanggalOff    string `json:"tanggal_off"` // YYYY-MM-DD WIB, "" = tidak tercatat
	TanggalDaftar string `json:"tanggal_daftar"`
	CutiMulai     string `json:"cuti_mulai"`
	CutiSelesai   string `json:"cuti_selesai"`
	Level         string `json:"level"`
	Tipe          string `json:"tipe"`
	Angkatan      string `json:"angkatan"`
	Kelas         string `json:"kelas"`
	Guru          string `json:"guru"`
}

type SantriAnalyticsOff struct {
	Counts   SantriAnalyticsOffCounts `json:"counts"`
	Months   []SantriAnalyticsPoint   `json:"months"`
	Reasons  []SantriAnalyticsPoint   `json:"reasons"`
	Rows     []SantriAnalyticsOffRow  `json:"rows"`
	RowTotal int64                    `json:"row_total"`
}

type SantriAnalyticsSummary struct {
	Total        int64   `json:"total"`
	Aktif        int64   `json:"aktif"`
	Cuti         int64   `json:"cuti"`
	Nonaktif     int64   `json:"nonaktif"`
	TidakLanjut  int64   `json:"tidak_lanjut"`
	ActiveRate   float64 `json:"active_rate"`
	RataRataUsia float64 `json:"rata_rata_usia"`
}

type SantriAnalyticsPoint struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Total int64  `json:"total"`
}

type SantriAnalyticsGrowthPoint struct {
	Month string `json:"month"`
	Total int64  `json:"total"`
}

type SantriAnalyticsCohortStatus struct {
	Angkatan    string `json:"angkatan"`
	Aktif       int64  `json:"aktif"`
	Cuti        int64  `json:"cuti"`
	Nonaktif    int64  `json:"nonaktif"`
	TidakLanjut int64  `json:"tidak_lanjut"`
	Lainnya     int64  `json:"lainnya"`
	Total       int64  `json:"total"`
}

type SantriAnalyticsDataQuality struct {
	Total               int64 `json:"total"`
	UsiaKosong          int64 `json:"usia_kosong"`
	DomisiliKosong      int64 `json:"domisili_kosong"`
	TanggalDaftarKosong int64 `json:"tanggal_daftar_kosong"`
	JenisKelaminKosong  int64 `json:"jenis_kelamin_kosong"`
}

type SantriAnalyticsRow struct {
	ID            int64  `json:"id"`
	IDMahasantri  string `json:"id_mahasantri"`
	Nama          string `json:"nama"`
	Usia          int64  `json:"usia"`
	JenisKelamin  string `json:"jenis_kelamin"`
	Domisili      string `json:"domisili"`
	TanggalDaftar string `json:"tanggal_daftar"`
	Angkatan      string `json:"angkatan"`
	AngkatanKelas string `json:"angkatan_kelas"`
	Level         string `json:"level"`
	Tipe          string `json:"tipe"`
	Status        string `json:"status"`
}

type SantriAnalyticsData struct {
	Summary              SantriAnalyticsSummary        `json:"summary"`
	Growth               []SantriAnalyticsGrowthPoint  `json:"growth"`
	AgeDistribution      []SantriAnalyticsPoint        `json:"age_distribution"`
	GenderDistribution   []SantriAnalyticsPoint        `json:"gender_distribution"`
	DomisiliDistribution []SantriAnalyticsPoint        `json:"domisili_distribution"`
	StatusDistribution   []SantriAnalyticsPoint        `json:"status_distribution"`
	StatusByAngkatan     []SantriAnalyticsCohortStatus `json:"status_by_angkatan"`
	LevelDistribution    []SantriAnalyticsPoint        `json:"level_distribution"`
	TipeDistribution     []SantriAnalyticsPoint        `json:"tipe_distribution"`
	DataQuality          SantriAnalyticsDataQuality    `json:"data_quality"`
	Rows                 []SantriAnalyticsRow          `json:"rows"`
	RowTotal             int64                         `json:"row_total"`
	Period               SantriAnalyticsPeriod         `json:"period"`
	Flow                 []SantriAnalyticsFlowPoint    `json:"flow"`
	FlowSummary          SantriAnalyticsFlowSummary    `json:"flow_summary"`
	FlowPrev             *SantriAnalyticsFlowSummary   `json:"flow_prev"`
	Off                  SantriAnalyticsOff            `json:"off"`
}
