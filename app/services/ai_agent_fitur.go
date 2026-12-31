package services

import "math"

// AILayananFitur holds the services behind the tools of the newer menus. A
// nil service means its tools are not offered. A new menu adds its service
// here, its tools in a *Tools() group, and its page in aiCakupan.
type AILayananFitur struct {
	Program    *LeadProgramService
	Ijazah     *ProgramIjazahService
	Link       *RegistrationService
	Affiliate  *AffiliateService
	Monitoring *KoordinatorMonitoringService
	Kunjungan  *KunjunganService
	Kelas      *KelasService
	Analitik   *SantriAnalyticsService
	Pesanan    *ProductOrderService
	Pengingat  *PengingatService
	Ujroh      *UjrohService
	Laporan    *LaporanService
	// Halaman detail guru (detail_guru): data akun, profil lengkap, jadwal
	// available, izin level, dan catatan riayah guru.
	Guru          *GuruService
	ProfilGuru    *GuruProfilService
	AvailableGuru *GuruAvailabilityService
	LevelGuru     *GuruTeachingLevelsService
	RiayahGuru    *RiayahService
}

// SetLayananFitur enables the tools of the newer menus.
func (s *AIAgentService) SetLayananFitur(f AILayananFitur) {
	s.fitur = f
	s.tools = s.buildTools()
}

// aiRolesIjazah mirrors routes.IjazahRoles; aiRolesKeuanganPenuh mirrors
// kuRole (Laporan Keuangan); aiRolesAffiliate mirrors the Affiliate page.
var (
	aiRolesIjazah        = []string{"super_admin", "admin_kelas", "cs"}
	aiRolesKeuanganPenuh = []string{"super_admin", "keuangan"}
	aiRolesAffiliate     = []string{"super_admin", "keuangan"}
)

// aiNama is a person outside the staff (program participant, buyer) as the
// AI may see them: the full name and phone need the contact permission.
func aiNama(contactOpen bool, item map[string]any, nama, noWA string) {
	if contactOpen {
		item["nama"], item["no_wa"] = nama, noWA
		return
	}
	item["nama_depan"] = aiSafeFirstName(nama)
}

// ids reads a list of 1..maks positive ids.
func (a aiArgs) ids(key string, maks int) ([]int64, error) {
	raw, ok := a.m[key].([]any)
	if !ok || len(raw) == 0 || len(raw) > maks {
		return nil, aiArgErr("%s wajib berisi 1–%d id", key, maks)
	}
	ids := make([]int64, 0, len(raw))
	for _, v := range raw {
		f, ok := v.(float64)
		if !ok || f < 1 || f != math.Trunc(f) {
			return nil, aiArgErr("%s harus bilangan bulat positif", key)
		}
		ids = append(ids, int64(f))
	}
	return ids, nil
}
