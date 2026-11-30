package usecase

import (
	"context"
	"fmt"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// DefaultLocationSearchLimit は地名・駅名検索で返す候補数の上限である。
const DefaultLocationSearchLimit = 6

// LocationSearcher は地名・住所・駅名から緯度・経度候補を検索する外部ポートである。
type LocationSearcher interface {
	SearchLocations(ctx context.Context, query string, limit int) ([]domain.LocationCandidate, error)
}

// Locations は地図検索・ピッカー向けの地名検索と地図リンク座標抽出の use case を実装する。
type Locations struct {
	searcher LocationSearcher
	resolver MapURLResolver
}

// NewLocations は Locations use case を配線する。
func NewLocations(searcher LocationSearcher, resolver MapURLResolver) *Locations {
	return &Locations{searcher: searcher, resolver: resolver}
}

// Search は地名・駅名クエリを検証し、一致する位置候補を返す。
func (u *Locations) Search(ctx context.Context, rawQuery string) ([]domain.LocationCandidate, error) {
	q, err := domain.ValidateLocationQuery(rawQuery)
	if err != nil {
		return nil, err
	}
	if u.searcher == nil {
		return []domain.LocationCandidate{}, nil
	}
	candidates, err := u.searcher.SearchLocations(ctx, q, DefaultLocationSearchLimit)
	if err != nil {
		return nil, fmt.Errorf("search locations: %w", err)
	}
	if candidates == nil {
		return []domain.LocationCandidate{}, nil
	}
	return candidates, nil
}

// ResolveURL は地図共有リンクを検証し、URL 文字列またはリダイレクト先から座標を抽出する。
// リンク自体は正しいが座標が見つからない場合は (nil, nil) を返す。
func (u *Locations) ResolveURL(ctx context.Context, rawURL string) (*domain.Coordinates, error) {
	normalized, err := domain.ValidateMapURL(rawURL)
	if err != nil {
		return nil, err
	}
	if normalized == nil {
		return nil, nil
	}
	if direct := domain.ExtractCoordinatesFromMapURL(*normalized); direct != nil {
		return direct, nil
	}
	if u.resolver == nil {
		return nil, nil
	}
	resolved, err := u.resolver.ResolveMapURL(ctx, *normalized)
	if err != nil {
		return nil, fmt.Errorf("resolve map url: %w", err)
	}
	return resolved, nil
}
