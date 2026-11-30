package infra

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

func TestHTTPMapURLResolverAndLocationSearcher(t *testing.T) {
	ctx := context.Background()

	t.Run("短縮URLのリダイレクト先HTMLに含まれる座標を安全に抽出できる", func(t *testing.T) {
		var redirectTarget string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/short" {
				http.Redirect(w, r, redirectTarget, http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><meta content="https://maps.google.com/maps/api/staticmap?center=35.681236%2C139.767125&zoom=16" property="og:image"></html>`))
		}))
		defer srv.Close()
		redirectTarget = srv.URL + "/place"

		u, _ := url.Parse(srv.URL)
		resolver := newHTTPMapURLResolverWithTransport(
			srv.Client().Transport,
			map[string]bool{u.Hostname(): true},
			true,
			nil,
		)
		coords, err := resolver.ResolveMapURL(ctx, srv.URL+"/short")
		if err != nil {
			t.Fatalf("ResolveMapURL err = %v", err)
		}
		if coords == nil || coords.Latitude != 35.681236 || coords.Longitude != 139.767125 {
			t.Fatalf("coords = %+v, want (35.681236, 139.767125)", coords)
		}
	})

	t.Run("許可リスト外のホストや非標準ポート・認証情報つきURLは遮断される", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example.com/@35.68,139.76", http.StatusFound)
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		resolver := newHTTPMapURLResolverWithTransport(
			srv.Client().Transport,
			map[string]bool{u.Hostname(): true},
			true,
			nil,
		)
		coords, err := resolver.ResolveMapURL(ctx, srv.URL+"/short")
		if err == nil || coords != nil {
			t.Fatalf("got = (%v, %v), want redirect block error", coords, err)
		}

		prodResolver := NewHTTPMapURLResolver(nil)
		for _, bad := range []string{
			"https://user:pass@maps.app.goo.gl/abc",
			"https://maps.app.goo.gl:8443/abc",
		} {
			parsed, _ := url.Parse(bad)
			if prodResolver.isAllowedURL(parsed) {
				t.Errorf("%q が許可された", bad)
			}
		}
	})

	t.Run("公開アドレス判定はループバック・プライベート・NAT64を拒否しグローバルIPを許可する", func(t *testing.T) {
		for _, raw := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "64:ff9b::1"} {
			if domain.IsPublicAddress(netip.MustParseAddr(raw)) {
				t.Errorf("%s が公開 IP として許可された", raw)
			}
		}
		if !domain.IsPublicAddress(netip.MustParseAddr("8.8.8.8")) {
			t.Error("グローバル IP 8.8.8.8 が拒否された")
		}
	})

	t.Run("地名検索はNominatimと国土地理院の結果を統合してキャッシュする", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/nominatim" {
				_, _ = w.Write([]byte(`[{"display_name":"渋谷駅, 東京都","lat":"35.658034","lon":"139.701636"}]`))
				return
			}
			_, _ = w.Write([]byte(`[{"geometry":{"coordinates":[139.691711,35.689487]},"properties":{"title":"東京都新宿区"}}]`))
		}))
		defer srv.Close()

		searcher := &HTTPLocationSearcher{
			client:       srv.Client(),
			nominatimURL: srv.URL + "/nominatim",
			gsiURL:       srv.URL + "/gsi",
			cache:        make(map[string]cachedLocations),
		}

		first, err := searcher.SearchLocations(ctx, "渋谷", 5)
		if err != nil || len(first) != 2 {
			t.Fatalf("first = (%+v, %v), want 2 candidates", first, err)
		}
		firstCalls := calls.Load()

		second, err := searcher.SearchLocations(ctx, "渋谷", 5)
		if err != nil || len(second) != 2 {
			t.Fatalf("second = (%+v, %v)", second, err)
		}
		if calls.Load() != firstCalls {
			t.Errorf("キャッシュが効かず外部呼び出しが増えた (%d -> %d)", firstCalls, calls.Load())
		}
	})

	t.Run("Nominatimが一時失敗し国土地理院が0件のときはエラーを返して空配列をキャッシュしない", func(t *testing.T) {
		var failNominatim atomic.Bool
		failNominatim.Store(true)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/nominatim" {
				if failNominatim.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = w.Write([]byte(`[{"display_name":"Brooklyn, NY","lat":"40.678178","lon":"-73.944158"}]`))
				return
			}
			_, _ = w.Write([]byte(`[]`))
		}))
		defer srv.Close()

		searcher := &HTTPLocationSearcher{
			client:       srv.Client(),
			nominatimURL: srv.URL + "/nominatim",
			gsiURL:       srv.URL + "/gsi",
			cache:        make(map[string]cachedLocations),
		}

		if got, err := searcher.SearchLocations(ctx, "Brooklyn", 5); err == nil || len(got) != 0 {
			t.Fatalf("一時障害時 got = (%+v, %v), want error", got, err)
		}

		failNominatim.Store(false)
		recovered, err := searcher.SearchLocations(ctx, "Brooklyn", 5)
		if err != nil || len(recovered) != 1 {
			t.Fatalf("回復後 got = (%+v, %v), want 1 candidate", recovered, err)
		}
	})
}
