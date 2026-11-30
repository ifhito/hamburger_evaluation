package infra

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

const (
	locationHTTPTimeout       = 4 * time.Second
	maxMapHTMLBytes           = 256 * 1024
	maxGeocodeBytes           = 64 * 1024
	maxLocationCache          = 256
	locationCacheTTL          = 30 * time.Minute
	locationUserAgent         = "BurgerStack/1.0 (+https://burger-stack.com)"
	maxOutboundGeocodeConns   = 4
	nominatimMinQueryInterval = 1100 * time.Millisecond
)

var errBlockedLocationAddress = errors.New("connection to a non-public address is not allowed")

var allowedMapHosts = map[string]bool{
	"maps.app.goo.gl":       true,
	"goo.gl":                true,
	"share.google":          true,
	"maps.google.com":       true,
	"www.google.com":        true,
	"google.com":            true,
	"maps.google.co.jp":     true,
	"www.google.co.jp":      true,
	"google.co.jp":          true,
	"www.openstreetmap.org": true,
	"openstreetmap.org":     true,
}

// newPublicSafeTransport は、DNS 解決後・ソケット接続直前に domain.IsPublicAddress を強制する Transport を返す。
// Go 標準の Happy Eyeballs(IPv6 → IPv4 フォールバック)を保ったまま、DNS リバインディングと内部網到達を防ぐ。
func newPublicSafeTransport(allow func(netip.Addr) bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   3 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return errBlockedLocationAddress
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !allow(ip) {
				return errBlockedLocationAddress
			}
			return nil
		},
	}
	return &http.Transport{
		Proxy:               nil,
		DialContext:         dialer.DialContext,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
	}
}

// HTTPMapURLResolver は Google マップの短縮リンクなどを安全に辿り、緯度・経度を取り出す。
// SSRF 対策として https スキーム・標準ポート・認証情報なし・許可ホスト一覧・公開アドレス検証・最大 5 リダイレクト・256KiB 上限を強制する。
type HTTPMapURLResolver struct {
	client           *http.Client
	allowedHosts     map[string]bool
	allowHTTPForTest bool
	searcher         usecase.LocationSearcher
}

var _ usecase.MapURLResolver = (*HTTPMapURLResolver)(nil)

// NewHTTPMapURLResolver は本番用の安全な HTTPMapURLResolver を構築する。
func NewHTTPMapURLResolver(searcher usecase.LocationSearcher) *HTTPMapURLResolver {
	return newHTTPMapURLResolverWithTransport(newPublicSafeTransport(domain.IsPublicAddress), allowedMapHosts, false, searcher)
}

func newHTTPMapURLResolverWithTransport(rt http.RoundTripper, hosts map[string]bool, allowHTTPForTest bool, searcher usecase.LocationSearcher) *HTTPMapURLResolver {
	r := &HTTPMapURLResolver{
		allowedHosts:     hosts,
		allowHTTPForTest: allowHTTPForTest,
		searcher:         searcher,
	}
	r.client = &http.Client{
		Transport: rt,
		Timeout:   locationHTTPTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !r.isAllowedURL(req.URL) {
				return fmt.Errorf("redirect to disallowed url %q", req.URL.Redacted())
			}
			return nil
		},
	}
	return r
}

func (r *HTTPMapURLResolver) isAllowedURL(u *url.URL) bool {
	if u == nil || u.User != nil {
		return false
	}
	schemeOK := strings.EqualFold(u.Scheme, "https") || (r.allowHTTPForTest && strings.EqualFold(u.Scheme, "http"))
	if !schemeOK {
		return false
	}
	if !r.allowHTTPForTest {
		if port := u.Port(); port != "" && port != "443" {
			return false
		}
	}
	host := strings.ToLower(u.Hostname())
	return r.allowedHosts[host]
}

// ResolveMapURL は地図リンクから座標を抽出する。許可外のドメインはネットワークアクセスを行わず (nil, nil) を返す。
func (r *HTTPMapURLResolver) ResolveMapURL(ctx context.Context, rawURL string) (*domain.Coordinates, error) {
	if direct := domain.ExtractCoordinatesFromMapURL(rawURL); direct != nil {
		return direct, nil
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, nil
	}
	// http://maps.app.goo.gl のような入力は安全な https に昇格して試みる。
	if strings.EqualFold(parsed.Scheme, "http") && !r.allowHTTPForTest {
		parsed.Scheme = "https"
	}
	if !r.isAllowedURL(parsed) {
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", locationUserAgent)
	req.Header.Set("Accept-Language", "ja,en;q=0.8")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	finalURL := resp.Request.URL.String()
	if coords := domain.ExtractCoordinatesFromMapURL(finalURL); coords != nil {
		return coords, nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMapHTMLBytes))
	if err != nil {
		return nil, err
	}
	if coords := domain.ExtractCoordinatesFromMapText(string(body)); coords != nil {
		return coords, nil
	}

	if r.searcher != nil {
		if q := domain.ExtractSearchQueryFromMapURL(finalURL); q != "" {
			if candidates, err := r.searcher.SearchLocations(ctx, q, 1); err == nil && len(candidates) > 0 {
				c := candidates[0].Coordinates
				return &c, nil
			}
		}
	}
	return nil, nil
}

type cachedLocations struct {
	items     []domain.LocationCandidate
	expiresAt time.Time
}

// HTTPLocationSearcher は OpenStreetMap Nominatim と国土地理院の住所検索を使って地名・駅名・住所から座標を検索する。
type HTTPLocationSearcher struct {
	client           *http.Client
	nominatimURL     string
	gsiURL           string
	enforceRateLimit bool

	flight singleflight.Group
	sem    chan struct{}

	paceMu        sync.Mutex
	nextNominatim time.Time

	mu    sync.Mutex
	cache map[string]cachedLocations
}

var _ usecase.LocationSearcher = (*HTTPLocationSearcher)(nil)

// NewHTTPLocationSearcher は本番用の HTTPLocationSearcher を構築する。
func NewHTTPLocationSearcher() *HTTPLocationSearcher {
	return &HTTPLocationSearcher{
		client: &http.Client{
			Transport: newPublicSafeTransport(domain.IsPublicAddress),
			Timeout:   locationHTTPTimeout,
		},
		nominatimURL:     "https://nominatim.openstreetmap.org/search",
		gsiURL:           "https://msearch.gsi.go.jp/address-search/AddressSearch",
		enforceRateLimit: true,
		sem:              make(chan struct{}, maxOutboundGeocodeConns),
		cache:            make(map[string]cachedLocations),
	}
}

func (s *HTTPLocationSearcher) getCached(key string, now time.Time) ([]domain.LocationCandidate, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.cache[key]; ok && now.Before(entry.expiresAt) {
		return append([]domain.LocationCandidate(nil), entry.items...), true
	}
	return nil, false
}

func (s *HTTPLocationSearcher) putCache(key string, results []domain.LocationCandidate, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		s.cache = make(map[string]cachedLocations)
	}
	if len(s.cache) >= maxLocationCache {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range s.cache {
			if now.After(v.expiresAt) {
				delete(s.cache, k)
				continue
			}
			if oldestKey == "" || v.expiresAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.expiresAt
			}
		}
		if len(s.cache) >= maxLocationCache && oldestKey != "" {
			delete(s.cache, oldestKey)
		}
	}
	s.cache[key] = cachedLocations{
		items:     append([]domain.LocationCandidate(nil), results...),
		expiresAt: now.Add(locationCacheTTL),
	}
}

// acquireNominatimSlot は OSM Nominatim の利用規約(最大 1 req/s)を守るために呼び出し間隔を調整する。
func (s *HTTPLocationSearcher) acquireNominatimSlot(ctx context.Context) error {
	if !s.enforceRateLimit {
		return nil
	}
	s.paceMu.Lock()
	now := time.Now()
	wait := s.nextNominatim.Sub(now)
	if wait <= 0 {
		s.nextNominatim = now.Add(nominatimMinQueryInterval)
		s.paceMu.Unlock()
		return nil
	}
	if wait > 2*time.Second {
		// 待ち行列が積み上がっているときは Nominatim を飛ばして国土地理院検索へフォールバックさせる。
		s.paceMu.Unlock()
		return errors.New("nominatim rate limit busy")
	}
	s.nextNominatim = s.nextNominatim.Add(nominatimMinQueryInterval)
	s.paceMu.Unlock()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// SearchLocations はキャッシュと singleflight を通して重複リクエストを束ね、地名・駅名・住所候補を検索する。
func (s *HTTPLocationSearcher) SearchLocations(ctx context.Context, query string, limit int) ([]domain.LocationCandidate, error) {
	if limit <= 0 {
		limit = 5
	}
	key := strings.ToLower(strings.TrimSpace(query)) + ":" + strconv.Itoa(limit)
	if cached, ok := s.getCached(key, time.Now()); ok {
		return cached, nil
	}

	val, err, _ := s.flight.Do(key, func() (any, error) {
		if cached, ok := s.getCached(key, time.Now()); ok {
			return cached, nil
		}
		if s.sem != nil {
			select {
			case s.sem <- struct{}{}:
				defer func() { <-s.sem }()
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		var results []domain.LocationCandidate
		var nomErr error
		if paceErr := s.acquireNominatimSlot(ctx); paceErr == nil {
			results, nomErr = s.queryNominatim(ctx, query, limit)
		} else {
			nomErr = paceErr
		}

		var gsiErr error
		if len(results) < limit && s.gsiURL != "" {
			var gsiItems []domain.LocationCandidate
			if gsiItems, gsiErr = s.queryGSI(ctx, query, limit-len(results)); gsiErr == nil {
				results = appendUniqueCandidates(results, gsiItems, limit)
			}
		}
		if len(results) == 0 {
			if nomErr != nil {
				return nil, nomErr
			}
			if gsiErr != nil {
				return nil, gsiErr
			}
		}

		// 片方の外部サービスが失敗している間の暫定結果はキャッシュせず、回復後に完全な結果を返せるようにする。
		if nomErr == nil && gsiErr == nil {
			s.putCache(key, results, time.Now())
		}
		return results, nil
	})
	if err != nil {
		return nil, err
	}
	items, _ := val.([]domain.LocationCandidate)
	return append([]domain.LocationCandidate(nil), items...), nil
}

func (s *HTTPLocationSearcher) queryNominatim(ctx context.Context, query string, limit int) ([]domain.LocationCandidate, error) {
	if s.nominatimURL == "" {
		return nil, nil
	}
	u, err := url.Parse(s.nominatimURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("format", "jsonv2")
	q.Set("q", query)
	q.Set("limit", strconv.Itoa(limit))
	q.Set("accept-language", "ja")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", locationUserAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nominatim status %d", resp.StatusCode)
	}

	var payload []struct {
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxGeocodeBytes)).Decode(&payload); err != nil {
		return nil, err
	}

	out := make([]domain.LocationCandidate, 0, len(payload))
	for _, item := range payload {
		lat, err1 := strconv.ParseFloat(item.Lat, 64)
		lng, err2 := strconv.ParseFloat(item.Lon, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		coords, err := domain.NewCoordinates(lat, lng)
		if err != nil {
			continue
		}
		name := strings.TrimSpace(item.DisplayName)
		if name == "" {
			continue
		}
		out = append(out, domain.LocationCandidate{DisplayName: name, Coordinates: coords})
	}
	return out, nil
}

func (s *HTTPLocationSearcher) queryGSI(ctx context.Context, query string, limit int) ([]domain.LocationCandidate, error) {
	u, err := url.Parse(s.gsiURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("q", query)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", locationUserAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gsi status %d", resp.StatusCode)
	}

	var payload []struct {
		Geometry struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"geometry"`
		Properties struct {
			Title string `json:"title"`
		} `json:"properties"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxGeocodeBytes)).Decode(&payload); err != nil {
		return nil, err
	}

	out := make([]domain.LocationCandidate, 0, min(limit, len(payload)))
	for _, item := range payload {
		if len(out) >= limit {
			break
		}
		if len(item.Geometry.Coordinates) < 2 {
			continue
		}
		// GeoJSON は [経度, 緯度] の順である。
		coords, err := domain.NewCoordinates(item.Geometry.Coordinates[1], item.Geometry.Coordinates[0])
		if err != nil {
			continue
		}
		title := strings.TrimSpace(item.Properties.Title)
		if title == "" {
			continue
		}
		out = append(out, domain.LocationCandidate{DisplayName: title, Coordinates: coords})
	}
	return out, nil
}

func appendUniqueCandidates(base, extra []domain.LocationCandidate, limit int) []domain.LocationCandidate {
	out := base
	for _, cand := range extra {
		if len(out) >= limit {
			break
		}
		dup := false
		for _, existing := range out {
			dLat := existing.Coordinates.Latitude - cand.Coordinates.Latitude
			dLng := existing.Coordinates.Longitude - cand.Coordinates.Longitude
			if dLat*dLat+dLng*dLng < 0.0001*0.0001 {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, cand)
		}
	}
	return out
}
