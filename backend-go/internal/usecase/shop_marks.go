package usecase

import (
	"context"
	"fmt"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// ShopMarkQuery は利用者のショップ訪問状態とマイマップ一覧を読むための契約である。
type ShopMarkQuery interface {
	GetViewerShopVisitState(ctx context.Context, userID, shopID string) (int64, *domain.ShopMark, error)
	ListUserMapEntries(ctx context.Context, targetUserID string, includeWantToGo bool, vis domain.ShopVisibility) ([]domain.UserMapRawEntry, error)
}

// ShopMarkState はショップ 1 件に対する閲覧者の更新後の訪問・ブックマーク状態である。
type ShopMarkState struct {
	ShopID        string
	ViewerMark    *domain.ShopMark
	ManualMark    *domain.ShopMark
	ViewerVisited bool
}

// ShopMarks はショップの「行った／行きたい」記録とマイマップ取得の use case を実装する。
type ShopMarks struct {
	shopQuery ShopQuery
	userQuery UserQuery
	markQuery ShopMarkQuery
	marks     *domain.ShopMarks
	photos    PhotoURLs
}

// NewShopMarks は ShopMarks use case を配線する。
func NewShopMarks(shopQuery ShopQuery, userQuery UserQuery, markQuery ShopMarkQuery, marks *domain.ShopMarks, photos PhotoURLs) *ShopMarks {
	if photos == nil {
		panic("usecase.NewShopMarks: nil PhotoURLs")
	}
	return &ShopMarks{
		shopQuery: shopQuery,
		userQuery: userQuery,
		markQuery: markQuery,
		marks:     marks,
		photos:    photos,
	}
}

func (u *ShopMarks) ensureVisibleShop(ctx context.Context, viewer domain.User, shopID string) error {
	detail, err := u.shopQuery.GetShopWithCreator(ctx, shopID)
	if err != nil {
		return fmt.Errorf("get shop for mark: %w", err)
	}
	if !domain.ShopVisibilityFor(&viewer).CanView(detail.Shop) {
		return domain.ErrShopNotFound
	}
	return nil
}

func (u *ShopMarks) loadState(ctx context.Context, userID, shopID string) (ShopMarkState, error) {
	reviewCount, manualMark, err := u.markQuery.GetViewerShopVisitState(ctx, userID, shopID)
	if err != nil {
		return ShopMarkState{}, fmt.Errorf("get viewer shop visit state: %w", err)
	}
	eff := domain.EffectiveVisitStatus(reviewCount, manualMark)
	return ShopMarkState{
		ShopID:        shopID,
		ViewerMark:    eff,
		ManualMark:    manualMark,
		ViewerVisited: eff != nil && *eff == domain.ShopMarkVisited,
	}, nil
}

// SetMark は可視のショップに対して利用者の手動マーク(visited / want_to_go)を保存し、最新の実効状態を返す。
func (u *ShopMarks) SetMark(ctx context.Context, viewer domain.User, shopID string, rawMark string) (ShopMarkState, error) {
	mark, err := domain.ParseShopMark(rawMark)
	if err != nil {
		return ShopMarkState{}, err
	}
	if err := u.ensureVisibleShop(ctx, viewer, shopID); err != nil {
		return ShopMarkState{}, err
	}
	if err := u.marks.Set(ctx, viewer.ID, shopID, mark); err != nil {
		return ShopMarkState{}, fmt.Errorf("set shop mark: %w", err)
	}
	return u.loadState(ctx, viewer.ID, shopID)
}

// ClearMark は可視のショップに対する利用者の手動マークを消去し、最新の実効状態を返す。
func (u *ShopMarks) ClearMark(ctx context.Context, viewer domain.User, shopID string) (ShopMarkState, error) {
	if err := u.ensureVisibleShop(ctx, viewer, shopID); err != nil {
		return ShopMarkState{}, err
	}
	if err := u.marks.Clear(ctx, viewer.ID, shopID); err != nil {
		return ShopMarkState{}, fmt.Errorf("clear shop mark: %w", err)
	}
	return u.loadState(ctx, viewer.ID, shopID)
}

// GetUserMap は対象ユーザーのマイマップ(行ったお店・本人のみ行きたいお店)を取得する。
func (u *ShopMarks) GetUserMap(ctx context.Context, viewer *domain.User, targetUserID string) (domain.UserMap, error) {
	if _, err := u.userQuery.GetActiveUserByID(ctx, targetUserID); err != nil {
		return domain.UserMap{}, fmt.Errorf("get user for map: %w", err)
	}
	includeWantToGo := domain.CanManageShopMarks(viewer, targetUserID)
	raw, err := u.markQuery.ListUserMapEntries(ctx, targetUserID, includeWantToGo, domain.ShopVisibilityFor(viewer))
	if err != nil {
		return domain.UserMap{}, fmt.Errorf("list user map entries: %w", err)
	}
	for i := range raw {
		if raw[i].Summary.PhotoKey != nil {
			url := u.photos.URL(*raw[i].Summary.PhotoKey)
			raw[i].Summary.PhotoURL = &url
		}
	}
	return domain.BuildUserMap(viewer, targetUserID, raw), nil
}
