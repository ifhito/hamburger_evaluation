package repository

import (
	"context"
	"fmt"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/repository/sqlcgen"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/rowmap"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// ShopMarkRepository は、sqlc 生成のクエリ上で domain.ShopMarkRepository を実装する。
type ShopMarkRepository struct {
	q *sqlcgen.Queries
}

// NewShopMarkRepository は db（通常は共有の pgx pool）をラップする。
func NewShopMarkRepository(db sqlcgen.DBTX) *ShopMarkRepository {
	return &ShopMarkRepository{q: sqlcgen.New(db)}
}

var _ domain.ShopMarkRepository = (*ShopMarkRepository)(nil)

// UpdateShopMark は利用者のショップ記録(1=行った、2=行きたい)を保存または上書きする。
func (r *ShopMarkRepository) UpdateShopMark(ctx context.Context, userID, shopID string, mark domain.ShopMark) error {
	code, err := rowmap.ShopMarkCode(mark)
	if err != nil {
		return fmt.Errorf("update shop mark: %w", err)
	}
	if err := r.q.UpsertUserShopMark(ctx, sqlcgen.UpsertUserShopMarkParams{
		UserID: userID,
		ShopID: shopID,
		Mark:   code,
	}); err != nil {
		return fmt.Errorf("update shop mark: %w", err)
	}
	return nil
}

// DiscardShopMark は利用者のショップ手動記録を消去する。
func (r *ShopMarkRepository) DiscardShopMark(ctx context.Context, userID, shopID string) error {
	if err := r.q.DeleteUserShopMark(ctx, sqlcgen.DeleteUserShopMarkParams{
		UserID: userID,
		ShopID: shopID,
	}); err != nil {
		return fmt.Errorf("discard shop mark: %w", err)
	}
	return nil
}
