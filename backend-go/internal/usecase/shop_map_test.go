package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/testutil/uid"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/testutil/uowtest"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

type fakeShopMapQuery struct {
	listMapShops      func(ctx context.Context, vis domain.ShopVisibility, markUserID *string, keyword string, bounds *domain.BoundingBox, limit int32) ([]domain.ShopListing, error)
	listUnresolvedLoc func(ctx context.Context, limit int32) ([]domain.Shop, error)
}

func (f *fakeShopMapQuery) ListMapShops(ctx context.Context, vis domain.ShopVisibility, markUserID *string, keyword string, bounds *domain.BoundingBox, limit int32) ([]domain.ShopListing, error) {
	if f.listMapShops == nil {
		panic("unexpected ListMapShops call")
	}
	return f.listMapShops(ctx, vis, markUserID, keyword, bounds, limit)
}

func (f *fakeShopMapQuery) ListUnresolvedShopLocations(ctx context.Context, limit int32) ([]domain.Shop, error) {
	if f.listUnresolvedLoc == nil {
		panic("unexpected ListUnresolvedShopLocations call")
	}
	return f.listUnresolvedLoc(ctx, limit)
}

type fakeShopMarkStore struct {
	marks       map[string]domain.ShopMark
	reviewCount map[string]int64
	entries     []domain.UserMapRawEntry
}

func (f *fakeShopMarkStore) UpdateShopMark(_ context.Context, userID, shopID string, mark domain.ShopMark) error {
	if f.marks == nil {
		f.marks = map[string]domain.ShopMark{}
	}
	f.marks[userID+":"+shopID] = mark
	return nil
}

func (f *fakeShopMarkStore) DiscardShopMark(_ context.Context, userID, shopID string) error {
	delete(f.marks, userID+":"+shopID)
	return nil
}

func (f *fakeShopMarkStore) GetViewerShopVisitState(_ context.Context, userID, shopID string) (int64, *domain.ShopMark, error) {
	cnt := f.reviewCount[userID+":"+shopID]
	if m, ok := f.marks[userID+":"+shopID]; ok {
		cp := m
		return cnt, &cp, nil
	}
	return cnt, nil, nil
}

func (f *fakeShopMarkStore) ListUserMapEntries(_ context.Context, _ string, _ bool, _ domain.ShopVisibility) ([]domain.UserMapRawEntry, error) {
	return f.entries, nil
}

type fakeMapResolver struct {
	coords *domain.Coordinates
	err    error
}

func (f fakeMapResolver) ResolveMapURL(_ context.Context, _ string) (*domain.Coordinates, error) {
	return f.coords, f.err
}

func TestShopMapAndMarksUsecase(t *testing.T) {
	alice := domain.User{ID: uid.N(1), Username: "alice"}
	bob := domain.User{ID: uid.N(2), Username: "bob"}
	ctx := context.Background()

	t.Run("ショップ作成時に短縮URLの座標が解決できれば座標つきで保存される", func(t *testing.T) {
		var saved domain.Shop
		repo := &fakeShopRepo{
			createShop: func(_ context.Context, shop domain.Shop) (domain.Shop, error) {
				shop.ID = uid.N(50)
				saved = shop
				return shop, nil
			},
		}
		resolved := &domain.Coordinates{Latitude: 35.658034, Longitude: 139.701636}
		uc := usecase.NewShops(
			&fakeShopQuery{},
			domain.NewShops(repo),
			stubPhotoURLs{},
			usecase.WithMapURLResolver(fakeMapResolver{coords: resolved}),
		)
		detail, err := uc.CreateWithLocation(ctx, alice, "Shibuya Burger", "https://maps.app.goo.gl/abc", nil, nil)
		if err != nil {
			t.Fatalf("CreateWithLocation err = %v", err)
		}
		if saved.Location == nil || detail.Location == nil || detail.Location.Latitude != 35.658034 {
			t.Errorf("saved location = %+v, detail = %+v", saved.Location, detail.Location)
		}
	})

	t.Run("行った・行きたいマークの保存と解除がレビュー件数と連動して実効ステータスを返す", func(t *testing.T) {
		activeShop := domain.ShopDetail{Shop: domain.Shop{ID: uid.N(10), Name: "Burger Spot", Status: domain.ShopStatusActive}}
		shopQ := &fakeShopQuery{
			getShopWithCreator: func(_ context.Context, id string) (domain.ShopDetail, error) {
				if id == activeShop.ID {
					return activeShop, nil
				}
				return domain.ShopDetail{}, domain.ErrShopNotFound
			},
		}
		userQ := &fakeUserQuery{
			getByID: activeUsersByID(alice, bob),
		}
		markStore := &fakeShopMarkStore{
			marks:       map[string]domain.ShopMark{},
			reviewCount: map[string]int64{},
		}
		marksUC := usecase.NewShopMarks(shopQ, userQ, markStore, domain.NewShopMarks(markStore), stubPhotoURLs{})

		// まず「行きたい」を記録する
		state, err := marksUC.SetMark(ctx, alice, activeShop.ID, "want_to_go")
		if err != nil {
			t.Fatalf("SetMark err = %v", err)
		}
		if state.ViewerMark == nil || *state.ViewerMark != domain.ShopMarkWantToGo || state.ViewerVisited {
			t.Errorf("state = %+v, want want_to_go", state)
		}

		// レビュー投稿済みの状態で手動マークを消去しても、実効ステータスは「行った(visited)」のまま残る
		markStore.reviewCount[alice.ID+":"+activeShop.ID] = 1
		cleared, err := marksUC.ClearMark(ctx, alice, activeShop.ID)
		if err != nil {
			t.Fatalf("ClearMark err = %v", err)
		}
		if cleared.ManualMark != nil || cleared.ViewerMark == nil || *cleared.ViewerMark != domain.ShopMarkVisited || !cleared.ViewerVisited {
			t.Errorf("cleared = %+v, want manual nil and viewer visited", cleared)
		}

		// 非公開(審査待ち・他人の作成)のショップへのマークは 404 になる
		if _, err := marksUC.SetMark(ctx, bob, uid.N(999), "visited"); !errors.Is(err, domain.ErrShopNotFound) {
			t.Errorf("err = %v, want ErrShopNotFound", err)
		}
	})

	t.Run("座標解決ワーカーは未解決ショップのURLから座標を取得して保存する", func(t *testing.T) {
		urlStr := "https://maps.app.goo.gl/xyz"
		mapQ := &fakeShopMapQuery{
			listUnresolvedLoc: func(_ context.Context, limit int32) ([]domain.Shop, error) {
				return []domain.Shop{{ID: uid.N(20), Name: "Unpinned", MapURL: &urlStr}}, nil
			},
		}
		var updatedLoc *domain.Coordinates
		var updatedAt time.Time
		repo := &fakeShopRepo{
			updateShopLocation: func(_ context.Context, _ string, _ *string, loc *domain.Coordinates, checkedAt time.Time) error {
				updatedLoc = loc
				updatedAt = checkedAt
				return nil
			},
		}
		resolved := &domain.Coordinates{Latitude: 35.6895, Longitude: 139.6917}
		worker := usecase.NewShopLocationWorker(mapQ, domain.NewShops(repo), fakeMapResolver{coords: resolved}, uowtest.Clock{}, 5)
		done, err := worker.RunOnce(ctx)
		if err != nil || done != 1 {
			t.Fatalf("RunOnce = (%d, %v), want (1, nil)", done, err)
		}
		if updatedLoc == nil || updatedLoc.Latitude != 35.6895 || updatedAt.IsZero() {
			t.Errorf("updated = (%+v, %v)", updatedLoc, updatedAt)
		}
	})
}
