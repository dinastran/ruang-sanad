package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
)

const (
	santriAnalyticsDefaultPeriode = "30d"
	santriOffPageSize             = 20
	santriFlowDayLimit            = 62 // longer ranges are bucketed per month
)

var santriPeriodeLabels = map[string]string{
	"today": "Hari ini", "yesterday": "Kemarin", "7d": "7 hari terakhir", "14d": "14 hari terakhir",
	"30d": "30 hari terakhir", "this_month": "Bulan ini", "month": "Bulan", "custom": "Rentang tanggal", "all": "Semua waktu",
}

// resolveSantriPeriod turns the preset (and Bulan / DateFrom / DateTo for
// month/custom) into an inclusive WIB date range.
func resolveSantriPeriod(f models.SantriAnalyticsFilters, now time.Time) (models.SantriAnalyticsPeriod, error) {
	key := strings.TrimSpace(f.Periode)
	if key == "" {
		key = santriAnalyticsDefaultPeriode
		// Old links (?date_from=…&date_to=…) keep working as a custom range.
		if f.DateFrom != "" || f.DateTo != "" {
			key = "custom"
		}
	}
	if _, ok := santriPeriodeLabels[key]; !ok {
		return models.SantriAnalyticsPeriod{}, errors.New("periode tidak valid")
	}
	today := time.Date(now.In(wib).Year(), now.In(wib).Month(), now.In(wib).Day(), 0, 0, 0, 0, wib)
	var from, to time.Time
	label := santriPeriodeLabels[key]
	switch key {
	case "today":
		from, to = today, today
	case "yesterday":
		from, to = today.AddDate(0, 0, -1), today.AddDate(0, 0, -1)
	case "7d", "14d", "30d":
		days := map[string]int{"7d": 7, "14d": 14, "30d": 30}[key]
		from, to = today.AddDate(0, 0, -(days - 1)), today
	case "this_month":
		from, to = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, wib), today
	case "month":
		m, err := time.ParseInLocation("2006-01", strings.TrimSpace(f.Bulan), wib)
		if err != nil {
			return models.SantriAnalyticsPeriod{}, errors.New("pilih bulan dengan format YYYY-MM")
		}
		from, to = m, m.AddDate(0, 1, -1)
		label = indoMonthYear(m)
	case "custom":
		var err error
		if from, err = parseDateOr(f.DateFrom, time.Time{}); err != nil {
			return models.SantriAnalyticsPeriod{}, errors.New("tanggal mulai tidak valid")
		}
		if to, err = parseDateOr(f.DateTo, today); err != nil {
			return models.SantriAnalyticsPeriod{}, errors.New("tanggal akhir tidak valid")
		}
		if from.IsZero() {
			from = to
		}
		if from.After(to) {
			return models.SantriAnalyticsPeriod{}, errors.New("tanggal mulai tidak boleh setelah tanggal akhir")
		}
	case "all":
		return models.SantriAnalyticsPeriod{Key: key, Label: label, Bucket: "month"}, nil
	}
	days := int(to.Sub(from).Hours()/24) + 1
	bucket := "day"
	if days > santriFlowDayLimit {
		bucket = "month"
	}
	prevTo := from.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	if key == "month" || key == "this_month" {
		// Compare with the previous calendar month (same day span for this_month).
		prevFrom = from.AddDate(0, -1, 0)
		prevTo = prevFrom.AddDate(0, 0, days-1)
		if last := from.AddDate(0, 0, -1); prevTo.After(last) {
			prevTo = last
		}
	}
	return models.SantriAnalyticsPeriod{
		Key: key, Label: label, From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Bucket: bucket,
		PrevFrom: prevFrom.Format(time.DateOnly), PrevTo: prevTo.Format(time.DateOnly),
	}, nil
}

func parseDateOr(raw string, def time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, nil
	}
	return time.ParseInLocation(time.DateOnly, raw, wib)
}

var indoMonths = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func indoMonthYear(t time.Time) string { return fmt.Sprintf("%s %d", indoMonths[t.Month()-1], t.Year()) }

// santriFlow builds the continuous day/month series of registrations and
// off santri for the period, plus its totals.
func (s *SantriAnalyticsService) santriFlow(ctx context.Context, f models.SantriAnalyticsFilters, p models.SantriAnalyticsPeriod) ([]models.SantriAnalyticsFlowPoint, models.SantriAnalyticsFlowSummary, error) {
	var sum models.SantriAnalyticsFlowSummary
	masuk, err := s.querier.SantriFlowMasuk(ctx, f, p.Bucket)
	if err != nil {
		return nil, sum, err
	}
	off, err := s.querier.SantriFlowOff(ctx, f, p.Bucket)
	if err != nil {
		return nil, sum, err
	}
	keys := flowKeys(p, masuk, off)
	out := make([]models.SantriAnalyticsFlowPoint, 0, len(keys))
	for _, k := range keys {
		pt := models.SantriAnalyticsFlowPoint{Key: k, Masuk: masuk[k], Cuti: off[k]["cuti"], Nonaktif: off[k]["nonaktif"], TidakLanjut: off[k]["tidak_lanjut"]}
		sum.Masuk += pt.Masuk
		sum.Cuti += pt.Cuti
		sum.Nonaktif += pt.Nonaktif
		sum.TidakLanjut += pt.TidakLanjut
		out = append(out, pt)
	}
	return out, sum, nil
}

// flowKeys lists every day/month in the period; for "all" it spans the
// first to the last month that has data.
func flowKeys(p models.SantriAnalyticsPeriod, masuk map[string]int64, off map[string]map[string]int64) []string {
	from, to := p.From, p.To
	if p.Key == "all" {
		for _, m := range []map[string]int64{masuk} {
			for k := range m {
				if len(k) == 7 && (from == "" || k < from) {
					from = k
				}
				if len(k) == 7 && k > to {
					to = k
				}
			}
		}
		for k := range off {
			if len(k) == 7 && (from == "" || k < from) {
				from = k
			}
			if len(k) == 7 && k > to {
				to = k
			}
		}
		if from == "" {
			return nil
		}
		from, to = from+"-01", to+"-01"
	}
	start, err1 := time.Parse(time.DateOnly, from)
	end, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || start.After(end) {
		return nil
	}
	keys := []string{}
	if p.Bucket == "month" {
		for m := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(end); m = m.AddDate(0, 1, 0) {
			keys = append(keys, m.Format("2006-01"))
		}
		return keys
	}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		keys = append(keys, d.Format(time.DateOnly))
	}
	return keys
}

func (s *SantriAnalyticsService) santriOff(ctx context.Context, f models.SantriAnalyticsFilters) (models.SantriAnalyticsOff, error) {
	var out models.SantriAnalyticsOff
	var err error
	if out.Counts, err = s.querier.SantriOffCounts(ctx, f); err != nil {
		return out, err
	}
	if out.Months, err = s.querier.SantriOffMonths(ctx, f); err != nil {
		return out, err
	}
	for i := range out.Months {
		if out.Months[i].Value == "tanpa" {
			out.Months[i].Label = "Tanggal tidak tercatat"
		} else if m, err := time.Parse("2006-01", out.Months[i].Value); err == nil {
			out.Months[i].Label = indoMonthYear(m)
		}
	}
	if out.Reasons, err = s.querier.SantriOffReasons(ctx, f, 6); err != nil {
		return out, err
	}
	if f.OffPage < 1 {
		f.OffPage = 1
	}
	out.Rows, out.RowTotal, err = s.querier.SantriOffList(ctx, f, santriOffPageSize, (f.OffPage-1)*santriOffPageSize)
	return out, err
}
