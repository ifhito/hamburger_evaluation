package query

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/repository/sqlcgen"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/rowmap"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

// ShopQuery は、sqlc 生成のクエリ上で usecase.ShopQuery と usecase.ShopMapQuery を実装する。
type ShopQuery struct {
	q *sqlcgen.Queries
}

// NewShopQuery は db（通常は共有の pgx pool）をラップする。
func NewShopQuery(db sqlcgen.DBTX) *ShopQuery {
	return &ShopQuery{q: sqlcgen.New(db)}
}

var (
	_ usecase.ShopQuery    = (*ShopQuery)(nil)
	_ usecase.ShopMapQuery = (*ShopQuery)(nil)
)

// ListShops は、keyword に一致する可視の shop を、sort の並び順で並べて、集計つきで返す。
func (r *ShopQuery) ListShops(ctx context.Context, vis domain.ShopVisibility, keyword string, sort usecase.ShopSort, limit, offset int32) ([]domain.ShopListing, bool, error) {
	var namePattern pgtype.Text
	if keyword != "" {
		namePattern = pgtype.Text{String: "%" + likeEscaper.Replace(keyword) + "%", Valid: true}
	}

	params := sqlcgen.ListShopsParams{ViewAll: vis.ViewAll, ViewerID: vis.ViewerID, NamePattern: namePattern, PageLimit: limit + 1, PageOffset: offset}
	var rows []sqlcgen.ListShopsRow
	var err error
	if sort == usecase.ShopSortNewest {
		var newestRows []sqlcgen.ListShopsByNewestRow
		newestRows, err = r.q.ListShopsByNewest(ctx, sqlcgen.ListShopsByNewestParams(params))
		rows = make([]sqlcgen.ListShopsRow, len(newestRows))
		for i, row := range newestRows {
			rows[i] = sqlcgen.ListShopsRow(row)
		}
	} else if sort == usecase.ShopSortRating {
		var ratedRows []sqlcgen.ListShopsByRatingRow
		ratedRows, err = r.q.ListShopsByRating(ctx, sqlcgen.ListShopsByRatingParams(params))
		rows = make([]sqlcgen.ListShopsRow, len(ratedRows))
		for i, row := range ratedRows {
			rows[i] = sqlcgen.ListShopsRow(row)
		}
	} else {
		rows, err = r.q.ListShops(ctx, params)
	}
	if err != nil {
		return nil, false, fmt.Errorf("list shops: %w", err)
	}
	rows, hasMore := trimPage(rows, limit)
	listings := make([]domain.ShopListing, 0, len(rows))
	for _, row := range rows {
		shop, err := rowmap.ShopWithLocation(row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL, row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt)
		if err != nil {
			return nil, false, fmt.Errorf("list shops: %w", err)
		}
		listings = append(listings, domain.ShopListing{Shop: shop, Summary: rowmap.ShopSummary(row.ReviewCount, row.AverageRating, row.PhotoKey)})
	}
	return listings, hasMore, nil
}

// ListMapShops は、座標を持つ可視のショップを表示範囲とキーワードで絞り込み、集計と閲覧者の訪問状態つきで返す。
func (r *ShopQuery) ListMapShops(ctx context.Context, vis domain.ShopVisibility, markUserID *string, keyword string, bounds *domain.BoundingBox, limit int32) ([]domain.ShopListing, error) {
	params := sqlcgen.ListMapShopsParams{
		MarkUserID: markUserID,
		ViewAll:    vis.ViewAll,
		ViewerID:   vis.ViewerID,
		PageLimit:  limit,
	}
	if keyword != "" {
		params.NamePattern = pgtype.Text{String: "%" + likeEscaper.Replace(keyword) + "%", Valid: true}
	}
	if bounds != nil {
		params.South = pgtype.Float8{Float64: bounds.South, Valid: true}
		params.North = pgtype.Float8{Float64: bounds.North, Valid: true}
		params.West = pgtype.Float8{Float64: bounds.West, Valid: true}
		params.East = pgtype.Float8{Float64: bounds.East, Valid: true}
	}
	rows, err := r.q.ListMapShops(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list map shops: %w", err)
	}
	listings := make([]domain.ShopListing, 0, len(rows))
	for _, row := range rows {
		shop, err := rowmap.ShopWithLocation(row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL, row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt)
		if err != nil {
			return nil, fmt.Errorf("list map shops: %w", err)
		}
		manualMark, err := rowmap.NullableShopMark(row.ViewerManualMark)
		if err != nil {
			return nil, fmt.Errorf("list map shops: %w", err)
		}
		eff := domain.EffectiveVisitStatus(row.ViewerReviewCount, manualMark)
		listings = append(listings, domain.ShopListing{
			Shop:          shop,
			Summary:       rowmap.ShopSummary(row.ReviewCount, row.AverageRating, row.PhotoKey),
			ViewerMark:    eff,
			ViewerVisited: eff != nil && *eff == domain.ShopMarkVisited,
		})
	}
	return listings, nil
}

// ListUnresolvedShopLocations は地図リンクがあるが座標未解決のショップを返す。
func (r *ShopQuery) ListUnresolvedShopLocations(ctx context.Context, limit int32) ([]domain.Shop, error) {
	rows, err := r.q.ListUnresolvedShopLocations(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list unresolved shop locations: %w", err)
	}
	shops := make([]domain.Shop, 0, len(rows))
	for _, row := range rows {
		shop, err := rowmap.ShopWithLocation(row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL, row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt)
		if err != nil {
			return nil, fmt.Errorf("list unresolved shop locations: %w", err)
		}
		shops = append(shops, shop)
	}
	return shops, nil
}

// GetShopWithCreator は shop とその creator を、集計(shop_stats の保存された値)つきで返す（Reviews は空のまま）。
func (r *ShopQuery) GetShopWithCreator(ctx context.Context, id string) (domain.ShopDetail, error) {
	row, err := r.q.GetShopWithCreator(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ShopDetail{}, fmt.Errorf("get shop with creator: %w", domain.ErrShopNotFound)
		}
		return domain.ShopDetail{}, fmt.Errorf("get shop with creator: %w", err)
	}
	shop, err := rowmap.ShopWithLocation(row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL, row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("get shop with creator: %w", err)
	}
	detail := domain.ShopDetail{Shop: shop, Summary: rowmap.ShopSummary(row.ReviewCount, row.AverageRating, row.PhotoKey)}
	if row.CreatorID != nil && row.CreatorUsername.Valid {
		detail.Creator = &domain.UserRef{ID: *row.CreatorID, Username: row.CreatorUsername.String}
	}
	return detail, nil
}

// ListShopReviews は、shop に紐づく burger の、discard されていない review を新しい順に返す。
func (r *ShopQuery) ListShopReviews(ctx context.Context, shopID string) ([]domain.ShopReview, error) {
	rows, err := r.q.ListShopReviews(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("list shop reviews: %w", err)
	}
	reviews := make([]domain.ShopReview, 0, len(rows))
	for _, row := range rows {
		burger := rowmap.ShopReviewBurger(row.BurgerID, row.BurgerName, row.AverageRating, row.ReviewCount, row.WeightedScore, row.Confidence)
		review := domain.ShopReview{
			ID:        row.ID,
			Rating:    int(row.Rating),
			CreatedAt: row.CreatedAt.Time,
			VisitedAt: rowmap.VisitedAt(row.VisitedAt),
			User:      &domain.UserRef{ID: row.UserID, Username: row.UserUsername},
			Burger:    &burger,
		}
		if row.Comment.Valid {
			comment := row.Comment.String
			review.Comment = &comment
		}
		if row.PhotoKey.Valid {
			key := row.PhotoKey.String
			review.PhotoKey = &key
		}
		reviews = append(reviews, review)
	}
	return reviews, nil
}

// ListShopsForModeration は、すべての shop をその creator とともに新しい順に返す。
func (r *ShopQuery) ListShopsForModeration(ctx context.Context, status *domain.ShopStatus, limit, offset int32) ([]domain.ShopDetail, bool, error) {
	var filter pgtype.Int2
	if status != nil {
		code, err := rowmap.ShopStatusCode(*status)
		if err != nil {
			return nil, false, fmt.Errorf("list shops for moderation: %w", err)
		}
		filter = pgtype.Int2{Int16: code, Valid: true}
	}
	rows, err := r.q.ListShopsForModeration(ctx, sqlcgen.ListShopsForModerationParams{
		StatusCode: filter, PageLimit: limit + 1, PageOffset: offset,
	})
	if err != nil {
		return nil, false, fmt.Errorf("list shops for moderation: %w", err)
	}
	rows, hasMore := trimPage(rows, limit)
	details := make([]domain.ShopDetail, 0, len(rows))
	for _, row := range rows {
		shop, err := rowmap.ShopWithLocation(row.ID, row.Name, row.Status, row.ModerationNote, row.MapURL, row.Latitude, row.Longitude, row.CreatorID, row.ClosedAt)
		if err != nil {
			return nil, false, fmt.Errorf("list shops for moderation: %w", err)
		}
		detail := domain.ShopDetail{Shop: shop}
		if row.CreatorID != nil && row.CreatorUsername.Valid {
			detail.Creator = &domain.UserRef{ID: *row.CreatorID, Username: row.CreatorUsername.String}
		}
		details = append(details, detail)
	}
	return details, hasMore, nil
}
