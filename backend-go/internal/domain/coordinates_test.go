package domain_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

func TestCoordinatesValidation(t *testing.T) {
	lat := 35.6812361
	lng := 139.7671248

	t.Run("両方 nil なら座標なしとして有効になる", func(t *testing.T) {
		got, err := domain.ValidateOptionalCoordinates(nil, nil)
		if err != nil || got != nil {
			t.Fatalf("got = (%v, %v), want (nil, nil)", got, err)
		}
	})

	t.Run("片方だけ指定すると検証エラーになる", func(t *testing.T) {
		for _, pair := range [][2]*float64{{&lat, nil}, {nil, &lng}} {
			_, err := domain.ValidateOptionalCoordinates(pair[0], pair[1])
			var vErr *domain.ValidationError
			if !errors.As(err, &vErr) {
				t.Fatalf("err = %v, want *domain.ValidationError", err)
			}
		}
	})

	t.Run("有効範囲内の緯度と経度は小数 6 桁に丸めて保持する", func(t *testing.T) {
		got, err := domain.ValidateOptionalCoordinates(&lat, &lng)
		if err != nil || got == nil {
			t.Fatalf("got = (%v, %v), want non-nil coordinates", got, err)
		}
		if got.Latitude != 35.681236 || got.Longitude != 139.767125 {
			t.Errorf("got = %+v, want (35.681236, 139.767125)", *got)
		}
	})

	t.Run("範囲外や非有限の値は検証エラーになる", func(t *testing.T) {
		cases := []struct {
			name string
			lat  float64
			lng  float64
		}{
			{"緯度が 90 を超える", 90.1, 139.7},
			{"緯度が -90 未満", -90.1, 139.7},
			{"経度が 180 を超える", 35.6, 180.1},
			{"経度が -180 未満", 35.6, -180.1},
			{"緯度が NaN", math.NaN(), 139.7},
			{"経度が無限大", 35.6, math.Inf(1)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := domain.NewCoordinates(tc.lat, tc.lng)
				var vErr *domain.ValidationError
				if !errors.As(err, &vErr) {
					t.Fatalf("err = %v, want *domain.ValidationError", err)
				}
			})
		}
	})
}

func TestBoundingBoxAndLocationQuery(t *testing.T) {
	t.Run("南西が北東以下の範囲なら有効な BoundingBox を返す", func(t *testing.T) {
		box, err := domain.NewBoundingBox(35.5, 139.5, 35.8, 139.9)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if box.South != 35.5 || box.East != 139.9 {
			t.Errorf("box = %+v", box)
		}
	})

	t.Run("南が北より大きい範囲や範囲外の値は検証エラーになる", func(t *testing.T) {
		for _, b := range [][4]float64{
			{36.0, 139.5, 35.5, 139.9},
			{35.5, 140.0, 35.8, 139.5},
			{-91.0, 139.5, 35.8, 139.9},
			{35.5, -181.0, 35.8, 139.9},
		} {
			if _, err := domain.NewBoundingBox(b[0], b[1], b[2], b[3]); err == nil {
				t.Errorf("bounds %v succeeded, want error", b)
			}
		}
	})

	t.Run("地名検索ワードは前後空白を除去し、空文字と長すぎる入力を拒否する", func(t *testing.T) {
		q, err := domain.ValidateLocationQuery("  渋谷駅  ")
		if err != nil || q != "渋谷駅" {
			t.Fatalf("got = (%q, %v), want (渋谷駅, nil)", q, err)
		}
		if _, err := domain.ValidateLocationQuery("   "); err == nil {
			t.Error("空白のみの検索ワードが通った")
		}
		if _, err := domain.ValidateLocationQuery(strings.Repeat("あ", domain.MaxLocationQueryChars+1)); err == nil {
			t.Error("上限を超える検索ワードが通った")
		}
	})
}

func TestExtractCoordinatesFromMapURLAndText(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantLat float64
		wantLng float64
		wantNil bool
	}{
		{
			name:    "Googleマップの施設ピン座標(!3d!4d)は画面中心(@)より優先して抽出される",
			url:     "https://www.google.com/maps/place/Burger+Shop/@35.680000,139.760000,17z/data=!3m1!4b1!4m6!3m5!1s0x0:0x1!8m2!3d35.681236!4d139.767125",
			wantLat: 35.681236,
			wantLng: 139.767125,
		},
		{
			name:    "Googleマップのクエリパラメータ q=緯度,経度 から抽出できる",
			url:     "https://maps.google.com/?q=35.658034,139.701636",
			wantLat: 35.658034,
			wantLng: 139.701636,
		},
		{
			name:    "Googleマップのパス /@緯度,経度 から抽出できる",
			url:     "https://www.google.co.jp/maps/@34.702485,135.495951,16z",
			wantLat: 34.702485,
			wantLng: 135.495951,
		},
		{
			name:    "OpenStreetMap の #map=zoom/lat/lng から抽出できる",
			url:     "https://www.openstreetmap.org/#map=18/35.689487/139.691711",
			wantLat: 35.689487,
			wantLng: 139.691711,
		},
		{
			name:    "短縮URLだけでは座標が含まれないため nil になる",
			url:     "https://maps.app.goo.gl/1K18Vqpq5exVUVks9",
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.ExtractCoordinatesFromMapURL(tt.url)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("got = %+v, want nil", *got)
				}
				return
			}
			if got == nil {
				t.Fatal("got nil, want coordinates")
			}
			if got.Latitude != tt.wantLat || got.Longitude != tt.wantLng {
				t.Errorf("got = %+v, want (%v, %v)", *got, tt.wantLat, tt.wantLng)
			}
		})
	}

	t.Run("HTML 本文に含まれる center パラメータから座標を抽出できる", func(t *testing.T) {
		html := `<meta content="https://maps.google.com/maps/api/staticmap?center=35.729503%2C139.7109&amp;zoom=16" property="og:image">`
		got := domain.ExtractCoordinatesFromMapText(html)
		if got == nil || got.Latitude != 35.729503 || got.Longitude != 139.7109 {
			t.Fatalf("got = %v, want (35.729503, 139.7109)", got)
		}
	})

	t.Run("GoogleマップURLから検索用の店舗名・住所文字列を取り出せる", func(t *testing.T) {
		got := domain.ExtractSearchQueryFromMapURL("https://maps.google.com/maps?q=%E6%9D%B1%E4%BA%AC%E9%83%BD%E6%B8%8B%E8%B0%B7%E5%8C%BA+Burger&ftid=0x123")
		if got != "東京都渋谷区 Burger" {
			t.Errorf("got = %q, want 東京都渋谷区 Burger", got)
		}
	})
}
