package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/handler"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/storage"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/testutil/uid"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

func (f *shopStoreFake) ListMapShops(_ context.Context, vis domain.ShopVisibility, markUserID *string, keyword string, bounds *domain.BoundingBox, limit int32) ([]domain.ShopListing, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []domain.ShopListing
	for _, d := range f.shops {
		if d.Location == nil || !vis.CanView(d.Shop) {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(d.Name), strings.ToLower(keyword)) {
			continue
		}
		if bounds != nil {
			if d.Location.Latitude < bounds.South || d.Location.Latitude > bounds.North ||
				d.Location.Longitude < bounds.West || d.Location.Longitude > bounds.East {
				continue
			}
		}
		item := domain.ShopListing{Shop: d.Shop, Summary: f.summaries[d.ID]}
		if markUserID != nil && *markUserID != "" {
			visited := domain.ShopMarkVisited
			if *markUserID == "admin-visited-test" {
				item.ViewerMark = &visited
				item.ViewerVisited = true
			}
		}
		out = append(out, item)
		if int32(len(out)) >= limit {
			break
		}
	}
	return out, nil
}

func (f *shopStoreFake) ListUnresolvedShopLocations(_ context.Context, _ int32) ([]domain.Shop, error) {
	return nil, nil
}

type handlerShopMarkStore struct {
	marks   map[string]domain.ShopMark
	reviews map[string]int64
	shops   *shopStoreFake
}

func (s *handlerShopMarkStore) UpdateShopMark(_ context.Context, userID, shopID string, mark domain.ShopMark) error {
	s.marks[userID+":"+shopID] = mark
	return nil
}

func (s *handlerShopMarkStore) DiscardShopMark(_ context.Context, userID, shopID string) error {
	delete(s.marks, userID+":"+shopID)
	return nil
}

func (s *handlerShopMarkStore) GetViewerShopVisitState(_ context.Context, userID, shopID string) (int64, *domain.ShopMark, error) {
	cnt := s.reviews[userID+":"+shopID]
	if m, ok := s.marks[userID+":"+shopID]; ok {
		cp := m
		return cnt, &cp, nil
	}
	return cnt, nil, nil
}

func (s *handlerShopMarkStore) ListUserMapEntries(_ context.Context, targetUserID string, includeWantToGo bool, vis domain.ShopVisibility) ([]domain.UserMapRawEntry, error) {
	var out []domain.UserMapRawEntry
	for _, d := range s.shops.shops {
		if !vis.CanView(d.Shop) {
			continue
		}
		cnt := s.reviews[targetUserID+":"+d.ID]
		var manual *domain.ShopMark
		if m, ok := s.marks[targetUserID+":"+d.ID]; ok {
			cp := m
			manual = &cp
		}
		if cnt == 0 && manual == nil {
			continue
		}
		if cnt == 0 && manual != nil && *manual == domain.ShopMarkWantToGo && !includeWantToGo {
			continue
		}
		out = append(out, domain.UserMapRawEntry{
			Shop:            d.Shop,
			Summary:         s.shops.summaries[d.ID],
			ManualMark:      manual,
			UserReviewCount: cnt,
			UserRatingSum:   cnt * 4,
		})
	}
	return out, nil
}

type handlerLocationStub struct{}

func (handlerLocationStub) SearchLocations(_ context.Context, q string, _ int) ([]domain.LocationCandidate, error) {
	return []domain.LocationCandidate{
		{DisplayName: q + " 周辺", Coordinates: domain.Coordinates{Latitude: 35.658034, Longitude: 139.701636}},
	}, nil
}

func (handlerLocationStub) ResolveMapURL(_ context.Context, rawURL string) (*domain.Coordinates, error) {
	if strings.Contains(rawURL, "maps.app.goo.gl") {
		return &domain.Coordinates{Latitude: 35.681236, Longitude: 139.767125}, nil
	}
	return nil, nil
}

func TestShopMapAndUserMapEndpoints(t *testing.T) {
	users, auth, codec := newAuthKit()
	alice := users.seed("alice", "alice@example.com", "Password123!")
	bob := users.seed("bob", "bob@example.com", "Password123!")
	aliceToken, _ := codec.Issue(alice.ID)
	bobToken, _ := codec.Issue(bob.ID)
	aliceAuth := "Bearer " + aliceToken
	bobAuth := "Bearer " + bobToken

	shibuya := domain.Coordinates{Latitude: 35.658034, Longitude: 139.701636}
	osaka := domain.Coordinates{Latitude: 34.702485, Longitude: 135.495951}
	repo := &shopStoreFake{
		shops: []domain.ShopDetail{
			{Shop: domain.Shop{ID: uid.N(1), Name: "Shibuya Craft", Status: domain.ShopStatusActive, Location: &shibuya}},
			{Shop: domain.Shop{ID: uid.N(2), Name: "Osaka Diner", Status: domain.ShopStatusActive, Location: &osaka}},
			{Shop: domain.Shop{ID: uid.N(3), Name: "Unpinned Shack", Status: domain.ShopStatusActive}},
		},
		reviews:   map[string][]domain.ShopReview{},
		summaries: map[string]domain.ShopSummary{},
	}
	markStore := &handlerShopMarkStore{
		marks:   map[string]domain.ShopMark{},
		reviews: map[string]int64{alice.ID + ":" + uid.N(3): 1},
		shops:   repo,
	}

	photos := storage.NewDisk(t.TempDir(), "/photos")
	shopsUC := usecase.NewShops(
		repo,
		domain.NewShops(repo),
		photos,
		usecase.WithShopMapQuery(repo),
		usecase.WithShopVisitQuery(markStore),
		usecase.WithMapURLResolver(handlerLocationStub{}),
	)
	marksUC := usecase.NewShopMarks(repo, users, markStore, domain.NewShopMarks(markStore), photos)
	locationsUC := usecase.NewLocations(handlerLocationStub{}, handlerLocationStub{})
	reviewRepo := newReviewStoreFake()

	router := handler.NewRouter(
		okPinger,
		auth,
		unusedSignups(),
		shopsUC,
		nil,
		reviewsUsecase(reviewRepo, photos),
		usersUsecase(users, hasherFake{}),
		nil,
		nil,
		nil,
		handler.WithShopMarks(marksUC),
		handler.WithLocations(locationsUC),
	)

	t.Run("GET /map/shops は表示範囲内の座標つきショップだけを返す", func(t *testing.T) {
		rec := do(router, http.MethodGet, "/map/shops?south=35.5&west=139.5&north=35.8&east=139.9", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var items []struct {
			ID        string  `json:"id"`
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].ID != uid.N(1) {
			t.Fatalf("items = %+v, want only Shibuya Craft", items)
		}

		// 不正な範囲指定は 422 になる
		bad := do(router, http.MethodGet, "/map/shops?south=abc&west=139&north=35&east=140", "", "")
		if bad.Code != http.StatusUnprocessableEntity {
			t.Errorf("invalid bounds status = %d, want 422", bad.Code)
		}
	})

	t.Run("行った・行きたいを記録するとマイマップに反映され、他人の閲覧では行きたいが隠される", func(t *testing.T) {
		putVisited := do(router, http.MethodPut, "/shops/"+uid.N(1)+"/mark", `{"mark":"visited"}`, aliceAuth)
		if putVisited.Code != http.StatusOK {
			t.Fatalf("put visited status = %d, body = %s", putVisited.Code, putVisited.Body)
		}
		putWant := do(router, http.MethodPut, "/shops/"+uid.N(2)+"/mark", `{"mark":"want_to_go"}`, aliceAuth)
		if putWant.Code != http.StatusOK {
			t.Fatalf("put want_to_go status = %d, body = %s", putWant.Code, putWant.Body)
		}

		// 本人のマイマップには「行った(2件: 渋谷 + レビュー投稿済み)」と「行きたい(1件: 大阪)」が両方返る
		selfMap := do(router, http.MethodGet, "/users/"+alice.ID+"/map", "", aliceAuth)
		if selfMap.Code != http.StatusOK {
			t.Fatalf("self map status = %d, body = %s", selfMap.Code, selfMap.Body)
		}
		var selfPayload struct {
			Shops          []map[string]any `json:"shops"`
			VisitedCount   int              `json:"visited_count"`
			WantToGoCount  *int             `json:"want_to_go_count"`
			CanManageMarks bool             `json:"can_manage_marks"`
		}
		if err := json.Unmarshal(selfMap.Body.Bytes(), &selfPayload); err != nil {
			t.Fatal(err)
		}
		if !selfPayload.CanManageMarks || selfPayload.VisitedCount != 2 || selfPayload.WantToGoCount == nil || *selfPayload.WantToGoCount != 1 || len(selfPayload.Shops) != 3 {
			t.Errorf("selfPayload = %+v, want visited=2 want=1 total=3", selfPayload)
		}

		// 他人(bob)が alice のマイマップを見ると「行った(2件)」だけが見え、「行きたい」は隠される
		otherMap := do(router, http.MethodGet, "/users/"+alice.ID+"/map", "", bobAuth)
		if otherMap.Code != http.StatusOK {
			t.Fatalf("other map status = %d, body = %s", otherMap.Code, otherMap.Body)
		}
		var otherPayload struct {
			Shops          []map[string]any `json:"shops"`
			VisitedCount   int              `json:"visited_count"`
			WantToGoCount  *int             `json:"want_to_go_count"`
			CanManageMarks bool             `json:"can_manage_marks"`
		}
		if err := json.Unmarshal(otherMap.Body.Bytes(), &otherPayload); err != nil {
			t.Fatal(err)
		}
		if otherPayload.CanManageMarks || otherPayload.WantToGoCount != nil || otherPayload.VisitedCount != 2 || len(otherPayload.Shops) != 2 {
			t.Errorf("otherPayload = %+v, want public visited=2 only", otherPayload)
		}
	})

	t.Run("地名検索とGoogleマップ共有リンクの座標抽出APIが動作する", func(t *testing.T) {
		searchRec := do(router, http.MethodGet, "/locations/search?q=%E6%B8%8B%E8%B0%B7", "", "")
		if searchRec.Code != http.StatusOK || !strings.Contains(searchRec.Body.String(), "35.658034") {
			t.Errorf("search status=%d body=%s", searchRec.Code, searchRec.Body)
		}

		resolveRec := do(router, http.MethodPost, "/locations/resolve-url", `{"map_url":"https://maps.app.goo.gl/test"}`, aliceAuth)
		if resolveRec.Code != http.StatusOK || !strings.Contains(resolveRec.Body.String(), `"resolved":true`) {
			t.Errorf("resolve status=%d body=%s", resolveRec.Code, resolveRec.Body)
		}
	})
}
