package query

import (
	"context"
	"fmt"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/repository/sqlcgen"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/rowmap"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

// ShopMarkQuery は、sqlc 生成のクエリ上で usecase.ShopMarkQuery を実装する。
type ShopMarkQuery struct {
	q *sqlcgen.Queries
}

// NewShopMarkQuery は db（通常は共有の pgx pool）をラップする。
func NewShopMarkQuery(db sqlcgen.DBTX) *ShopMarkQuery {
	return &ShopMarkQuery{q: sqlcgen.New(db)}
}

var _ usecase.ShopMarkQuery = (*ShopMarkQuery)(nil)

// GetViewerShopVisitState は、指定ショップに対する閲覧者の有効なレビュー件数と手動マークを取得する。
func (r *ShopMarkQuery) GetViewerShopVisitState(ctx context.Context, userID, shopID string) (int64, *domain.ShopMark, error) {
	row, err := r.q.GetViewerShopVisitState(ctx, sqlcgen.GetViewerShopVisitStateParams{
		ShopID: shopID,
		UserID: userID,
	})
	if err != nil {
		return 0, nil, fmt.Errorf("get viewer shop visit state: %w", err)
	}
	mark, err := rowmap.ShopMark(row.ManualMark)
	if err != nil {
		return 0, nil, fmt.Errorf("get viewer shop visit state: %w", err)
	}
	return row.ReviewCount, mark, nil
}

// ListUserMapEntries は、対象ユーザーがレビュー投稿またはマークした可視のショップ一覧を取得する。
func (r *ShopMarkQuery) ListUserMapEntries(ctx context.Context, targetUserID string, includeWantToGo bool, vis domain.ShopVisibility) ([]domain.UserMapRawEntry, error) {
	rows, err := r.q.ListUserMapEntries(ctx, sqlcgen.ListUserMapEntriesParams{
		TargetUserID:    targetUserID,
		IncludeWantToGo: includeWantToGo,
		ViewAll:         vis.ViewAll,
		ViewerID:        vis.ViewerID,
	})
	if err != nil {
		return nil, fmt.Errorf("list user map entries: %w", err)
	}
	entries := make([]domain.UserMapRawEntry, 0, len(rows))
	for _, row := range rows {
		shop, err := rowmap.ShopWithLocation(row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL, row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt)
		if err != nil {
			return nil, fmt.Errorf("list user map entries: %w", err)
		}
		manualMark, err := rowmap.NullableShopMark(row.ManualMark)
		if err != nil {
			return nil, fmt.Errorf("list user map entries: %w", err)
		}
		entries = append(entries, domain.UserMapRawEntry{
			Shop:            shop,
			Summary:         rowmap.ShopSummary(row.ReviewCount, row.AverageRating, row.PhotoKey),
			ManualMark:      manualMark,
			MarkedAt:        rowmap.ClosedAt(row.MarkedAt),
			UserReviewCount: row.UserReviewCount,
			UserRatingSum:   row.UserRatingSum,
			LastVisitedAt:   rowmap.ClosedAt(row.LastVisitedAt),
			LatestReviewID:  row.LatestReviewID,
		})
	}
	return entries, nil
}
