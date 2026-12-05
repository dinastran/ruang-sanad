package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetLinkZoomValidasi(t *testing.T) {
	f := setupKelasPerubahan(t)
	service := NewKelasService(f.querier)
	cases := []struct {
		link string
		ok   bool
	}{
		{"https://zoom.us/j/1234567890?pwd=abc", true},
		{"https://us02web.zoom.us/j/1234567890", true},
		{"  https://meet.google.com/abc-defg-hij  ", true},
		{"", true},
		{"http://zoom.us/j/123", false},
		{"https://evil.com/zoom.us", false},
		{"https://zoom.us.evil.com/j/1", false},
		{"https://notzoom.us/j/1", false},
		{"zoom.us/j/123", false},
		{"https://zoom.us/j/" + string(make([]byte, 500)), false},
	}
	for _, c := range cases {
		err := service.SetLinkZoom(f.kelasID, c.link)
		if c.ok {
			require.NoError(t, err, c.link)
		} else {
			require.Error(t, err, c.link)
		}
	}
	require.NoError(t, service.SetLinkZoom(f.kelasID, " https://us02web.zoom.us/j/99 "))
	kelas, err := f.querier.GetKelasByID(context.Background(), f.kelasID)
	require.NoError(t, err)
	require.Equal(t, "https://us02web.zoom.us/j/99", kelas.LinkZoom)

	require.NoError(t, service.SetPengingatPilot(f.kelasID, true))
	kelas, err = f.querier.GetKelasByID(context.Background(), f.kelasID)
	require.NoError(t, err)
	require.EqualValues(t, 1, kelas.PengingatPilot)
	require.Error(t, service.SetLinkZoom(999999, ""), "kelas tidak ada")
}
