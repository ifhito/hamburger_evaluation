package domain

import (
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// MaxLocationQueryChars は地名・駅名検索ワードの文字数の上限(Unicode のコードポイント数)である。
const MaxLocationQueryChars = 100

// Coordinates は地球上の緯度・経度を表す値オブジェクトである。
// DB の CHECK 制約 shops_latitude_range_check / shops_longitude_range_check と同じ範囲(-90〜90、-180〜180)を持つ。
type Coordinates struct {
	Latitude  float64
	Longitude float64
}

// NewCoordinates は緯度・経度が有限かつ有効範囲内であることを確かめて Coordinates を返す。
func NewCoordinates(lat, lng float64) (Coordinates, error) {
	var issues []Message
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		issues = append(issues, Msg(keyLatitudeRange))
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		issues = append(issues, Msg(keyLongitudeRange))
	}
	if len(issues) > 0 {
		return Coordinates{}, NewValidationError(issues...)
	}
	// 小数 6 桁(約 11 cm 精度)に丸め、浮動小数点の端数ノイズを揃える。
	return Coordinates{
		Latitude:  roundHalfAwayFromZero(lat, 1_000_000),
		Longitude: roundHalfAwayFromZero(lng, 1_000_000),
	}, nil
}

// ValidateOptionalCoordinates は任意の緯度・経度ペアを検証する。
// 両方 nil なら「座標なし」(nil, nil)、片方だけ nil なら 422、両方あれば範囲を検証して返す。
func ValidateOptionalCoordinates(lat, lng *float64) (*Coordinates, error) {
	if lat == nil && lng == nil {
		return nil, nil
	}
	if lat == nil || lng == nil {
		return nil, NewValidationError(Msg(keyCoordinatesIncomplete))
	}
	coords, err := NewCoordinates(*lat, *lng)
	if err != nil {
		return nil, err
	}
	return &coords, nil
}

// BoundingBox は地図の表示範囲(南・西・北・東の緯度・経度)を表す値オブジェクトである。
type BoundingBox struct {
	South float64
	West  float64
	North float64
	East  float64
}

// NewBoundingBox は地図の表示範囲を検証して BoundingBox を返す。
// 南北は south <= north が必須であり、東西は日付変更線を跨がない範囲(west <= east)を扱う。
func NewBoundingBox(south, west, north, east float64) (BoundingBox, error) {
	for _, v := range []float64{south, west, north, east} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return BoundingBox{}, NewValidationError(Msg(keyBoundingBoxInvalid))
		}
	}
	if south < -90 || north > 90 || south > north {
		return BoundingBox{}, NewValidationError(Msg(keyBoundingBoxInvalid))
	}
	if west < -180 || east > 180 || west > east {
		return BoundingBox{}, NewValidationError(Msg(keyBoundingBoxInvalid))
	}
	return BoundingBox{South: south, West: west, North: north, East: east}, nil
}

// ValidateLocationQuery は地名・駅名検索の入力文字列を検証し、前後の空白を取り除いた値を返す。
func ValidateLocationQuery(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", NewValidationError(Msg(keyLocationQueryBlank))
	}
	if exceedsChars(trimmed, MaxLocationQueryChars) {
		return "", NewValidationError(Msg(keyLocationQueryTooLong, MaxLocationQueryChars))
	}
	return trimmed, nil
}

// LocationCandidate は地名・住所・駅名検索の候補 1 件を表す。
type LocationCandidate struct {
	DisplayName string
	Coordinates Coordinates
}

var (
	// Google Maps の !3d<lat>!4d<lng> は施設ピンの正確な座標を表す(画面中心の @lat,lng より優先度が高い)。
	placePinPattern = regexp.MustCompile(`!3d([+-]?[0-9]+(?:\.[0-9]+)?)!4d([+-]?[0-9]+(?:\.[0-9]+)?)`)
	// Google Maps の静的プレビュー画像 URL などに含まれる center=<lat>,<lng> または center=<lat>%2C<lng>。
	centerParamPattern = regexp.MustCompile(`(?i)(?:[?&]|^)center=([+-]?[0-9]+(?:\.[0-9]+)?)(?:,|%2C)([+-]?[0-9]+(?:\.[0-9]+)?)`)
	// Google Maps URL パス内の /@<lat>,<lng> パターン。
	atCoordPattern = regexp.MustCompile(`/@([+-]?[0-9]+(?:\.[0-9]+)?),([+-]?[0-9]+(?:\.[0-9]+)?)`)
	// OpenStreetMap などの #map=<zoom>/<lat>/<lng> パターン。
	osmHashPattern = regexp.MustCompile(`#map=[0-9.]+/([+-]?[0-9]+(?:\.[0-9]+)?)/([+-]?[0-9]+(?:\.[0-9]+)?)`)
	// クエリパラメータ内の素の "<lat>,<lng>" パターン。
	latLngPairPattern = regexp.MustCompile(`^\s*([+-]?[0-9]+(?:\.[0-9]+)?)\s*,\s*([+-]?[0-9]+(?:\.[0-9]+)?)\s*$`)
)

func parseCoordinateMatch(latStr, lngStr string) *Coordinates {
	lat, err1 := strconv.ParseFloat(latStr, 64)
	lng, err2 := strconv.ParseFloat(lngStr, 64)
	if err1 != nil || err2 != nil {
		return nil
	}
	// 0,0(ギニア湾沖)は未設定のプレースホルダーとして現れることがあるため自動抽出からは除外する。
	if lat == 0 && lng == 0 {
		return nil
	}
	coords, err := NewCoordinates(lat, lng)
	if err != nil {
		return nil
	}
	return &coords
}

// ExtractCoordinatesFromMapURL は Google マップや OpenStreetMap などの URL 文字列から座標を取り出す。
// 短縮 URL(maps.app.goo.gl など)で URL 自体に座標が含まれない場合は nil を返す。
func ExtractCoordinatesFromMapURL(raw string) *Coordinates {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	// 1. 施設ピンの厳密な座標(!3d...!4d...)を最優先する。最後に出現するペアが選択中の施設ピンになる。
	if matches := placePinPattern.FindAllStringSubmatch(trimmed, -1); len(matches) > 0 {
		for i := len(matches) - 1; i >= 0; i-- {
			if c := parseCoordinateMatch(matches[i][1], matches[i][2]); c != nil {
				return c
			}
		}
	}
	// 2. URL としてパースし、クエリパラメータ(ll, q, query, center, destination)とフラグメントを調べる。
	if u, err := url.Parse(trimmed); err == nil {
		q := u.Query()
		for _, key := range []string{"ll", "q", "query", "center", "destination"} {
			val := q.Get(key)
			if val == "" {
				continue
			}
			// loc:35.68,139.76 のような接頭辞に対応
			cleaned := strings.TrimPrefix(strings.TrimSpace(val), "loc:")
			if m := latLngPairPattern.FindStringSubmatch(cleaned); len(m) == 3 {
				if c := parseCoordinateMatch(m[1], m[2]); c != nil {
					return c
				}
			}
		}
		if u.Fragment != "" {
			if m := osmHashPattern.FindStringSubmatch("#" + u.Fragment); len(m) == 3 {
				if c := parseCoordinateMatch(m[1], m[2]); c != nil {
					return c
				}
			}
		}
	}
	// 3. パス内の /@<lat>,<lng>
	if m := atCoordPattern.FindStringSubmatch(trimmed); len(m) == 3 {
		if c := parseCoordinateMatch(m[1], m[2]); c != nil {
			return c
		}
	}
	return nil
}

// ExtractCoordinatesFromMapText は短縮 URL のリダイレクト先 HTML やヘッダー文字列から座標を取り出す。
// !3d<lat>!4d<lng> → center=<lat>,<lng> → /@<lat>,<lng> の優先順で探索する。
func ExtractCoordinatesFromMapText(text string) *Coordinates {
	if text == "" {
		return nil
	}
	if matches := placePinPattern.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		for _, m := range matches {
			if c := parseCoordinateMatch(m[1], m[2]); c != nil {
				return c
			}
		}
	}
	if matches := centerParamPattern.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		for _, m := range matches {
			if c := parseCoordinateMatch(m[1], m[2]); c != nil {
				return c
			}
		}
	}
	if matches := atCoordPattern.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		for _, m := range matches {
			if c := parseCoordinateMatch(m[1], m[2]); c != nil {
				return c
			}
		}
	}
	return nil
}

// ExtractSearchQueryFromMapURL は Google マップ URL の ?q= や /maps/place/<name> から施設名・住所文字列を取り出す。
// リダイレクト先に座標が直接含まれない場合の住所検索フォールバックに使う。
func ExtractSearchQueryFromMapURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	for _, key := range []string{"q", "query"} {
		if v := strings.TrimSpace(u.Query().Get(key)); v != "" {
			return v
		}
	}
	const prefix = "/maps/place/"
	if idx := strings.Index(u.Path, prefix); idx >= 0 {
		rest := u.Path[idx+len(prefix):]
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			rest = rest[:slash]
		}
		if decoded, err := url.PathUnescape(strings.ReplaceAll(rest, "+", " ")); err == nil {
			return strings.TrimSpace(decoded)
		}
	}
	return ""
}
