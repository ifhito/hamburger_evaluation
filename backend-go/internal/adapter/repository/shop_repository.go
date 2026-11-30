package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/repository/sqlcgen"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/rowmap"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// ShopRepository は、sqlc 生成のクエリ上で domain.ShopRepository を実装する。
// 書き込み（作成、詳細の更新、座標の更新、status の更新、閉業の更新）だけを担い、読み取りは
// adapter/query の ShopQuery が担う。smallint の status コードと
// domain.ShopStatus との対応づけは rowmap にある。
type ShopRepository struct {
	q *sqlcgen.Queries
}

// NewShopRepository は db（通常は共有の pgx pool）をラップする。
func NewShopRepository(db sqlcgen.DBTX) *ShopRepository {
	return &ShopRepository{q: sqlcgen.New(db)}
}

var _ domain.ShopRepository = (*ShopRepository)(nil)

func mapShopModel(row sqlcgen.Shop) (domain.Shop, error) {
	return rowmap.ShopWithLocation(
		row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL,
		row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt,
	)
}

// CreateShop は（検証済みの）shop を insert し、生成された id を持つ shop を返す。
func (r *ShopRepository) CreateShop(ctx context.Context, shop domain.Shop) (domain.Shop, error) {
	code, err := rowmap.ShopStatusCode(shop.Status)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("create shop: %w", err)
	}
	lat, lng := coordinatesOrNull(shop.Location)
	checkedAt := shop.LocationCheckedAt
	if checkedAt == nil && shop.Location != nil {
		now := time.Now().UTC()
		checkedAt = &now
	}
	row, err := r.q.CreateShop(ctx, sqlcgen.CreateShopParams{
		Name:              shop.Name,
		Status:            code,
		ModerationNote:    textOrNull(shop.ModerationNote),
		MapURL:            textOrNull(shop.MapURL),
		Latitude:          lat,
		Longitude:         lng,
		LocationCheckedAt: timestamptzOrNull(checkedAt),
		CreatorID:         shop.CreatorID,
	})
	if err != nil {
		return domain.Shop{}, fmt.Errorf("create shop: %w", err)
	}
	created, err := mapShopModel(row)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("create shop: %w", err)
	}
	return created, nil
}

// UpdateShopName は、id の shop の name と map_url だけを永続化し、保存された行を返す。
// 読み取りから書き込みまでの間に shop が消えた場合は domain.ErrShopNotFound を返す。
func (r *ShopRepository) UpdateShopName(ctx context.Context, id string, name string, mapURL *string) (domain.Shop, error) {
	row, err := r.q.UpdateShopName(ctx, sqlcgen.UpdateShopNameParams{ID: id, Name: name, MapURL: textOrNull(mapURL)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Shop{}, fmt.Errorf("update shop name: %w", domain.ErrShopNotFound)
		}
		return domain.Shop{}, fmt.Errorf("update shop name: %w", err)
	}
	updated, err := mapShopModel(row)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("update shop name: %w", err)
	}
	return updated, nil
}

// UpdateShopDetails は、id の shop の name・map_url・座標・座標確認時刻を 1 文で更新し、保存された行を返す。
func (r *ShopRepository) UpdateShopDetails(ctx context.Context, id string, name string, mapURL *string, location *domain.Coordinates, checkedAt *time.Time) (domain.Shop, error) {
	lat, lng := coordinatesOrNull(location)
	row, err := r.q.UpdateShopDetails(ctx, sqlcgen.UpdateShopDetailsParams{
		ID:                id,
		Name:              name,
		MapURL:            textOrNull(mapURL),
		Latitude:          lat,
		Longitude:         lng,
		LocationCheckedAt: timestamptzOrNull(checkedAt),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Shop{}, fmt.Errorf("update shop details: %w", domain.ErrShopNotFound)
		}
		return domain.Shop{}, fmt.Errorf("update shop details: %w", err)
	}
	updated, err := mapShopModel(row)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("update shop details: %w", err)
	}
	return updated, nil
}

// UpdateShopLocation は、まだ座標も確認時刻も入っておらず map_url が変わっていない行に限り、座標と確認時刻を保存する。
func (r *ShopRepository) UpdateShopLocation(ctx context.Context, id string, expectedMapURL *string, location *domain.Coordinates, checkedAt time.Time) error {
	lat, lng := coordinatesOrNull(location)
	if err := r.q.UpdateShopLocation(ctx, sqlcgen.UpdateShopLocationParams{
		ID:                id,
		Latitude:          lat,
		Longitude:         lng,
		LocationCheckedAt: timestamptzOrNull(&checkedAt),
		MapURL:            textOrNull(expectedMapURL),
	}); err != nil {
		return fmt.Errorf("update shop location: %w", err)
	}
	return nil
}

// UpdateShopStatus は、id の shop の status と moderation note だけを永続化し、保存された行を返す。
func (r *ShopRepository) UpdateShopStatus(ctx context.Context, id string, status domain.ShopStatus, note *string) (domain.Shop, error) {
	code, err := rowmap.ShopStatusCode(status)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("update shop status: %w", err)
	}
	row, err := r.q.UpdateShopStatus(ctx, sqlcgen.UpdateShopStatusParams{
		ID:             id,
		Status:         code,
		ModerationNote: textOrNull(note),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Shop{}, fmt.Errorf("update shop status: %w", domain.ErrShopNotFound)
		}
		return domain.Shop{}, fmt.Errorf("update shop status: %w", err)
	}
	updated, err := mapShopModel(row)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("update shop status: %w", err)
	}
	return updated, nil
}

// UpdateShopClosedAt は、id の shop の closed_at だけを永続化し、保存された行を返す。
func (r *ShopRepository) UpdateShopClosedAt(ctx context.Context, id string, closedAt *time.Time) (domain.Shop, error) {
	row, err := r.q.UpdateShopClosedAt(ctx, sqlcgen.UpdateShopClosedAtParams{ID: id, ClosedAt: timestamptzOrNull(closedAt)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Shop{}, fmt.Errorf("update shop closed_at: %w", domain.ErrShopNotFound)
		}
		return domain.Shop{}, fmt.Errorf("update shop closed_at: %w", err)
	}
	updated, err := mapShopModel(row)
	if err != nil {
		return domain.Shop{}, fmt.Errorf("update shop closed_at: %w", err)
	}
	return updated, nil
}

// textOrNull は、省略可能な string を null 許容な pgx の形式に変換する。
func textOrNull(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// timestamptzOrNull は、省略可能な time.Time を null 許容な pgx の形式に変換する。
func timestamptzOrNull(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// coordinatesOrNull は、省略可能な domain.Coordinates を null 許容な pgx の緯度・経度ペアに変換する。
func coordinatesOrNull(loc *domain.Coordinates) (pgtype.Float8, pgtype.Float8) {
	if loc == nil {
		return pgtype.Float8{}, pgtype.Float8{}
	}
	return pgtype.Float8{Float64: loc.Latitude, Valid: true}, pgtype.Float8{Float64: loc.Longitude, Valid: true}
}
