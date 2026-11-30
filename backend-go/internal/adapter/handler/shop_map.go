package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

type mapShopResponse struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Status        string   `json:"status"`
	MapURL        *string  `json:"map_url"`
	ClosedAt      *string  `json:"closed_at"`
	Latitude      float64  `json:"latitude"`
	Longitude     float64  `json:"longitude"`
	PhotoURL      *string  `json:"photo_url"`
	AverageRating *float64 `json:"average_rating"`
	ReviewCount   int64    `json:"review_count"`
	CanMark       bool     `json:"can_mark"`
	ViewerMark    *string  `json:"viewer_mark"`
	ViewerVisited bool     `json:"viewer_visited"`
}

func newMapShopResponse(item domain.ShopListing) (mapShopResponse, bool) {
	if item.Location == nil {
		return mapShopResponse{}, false
	}
	return mapShopResponse{
		ID:            item.ID,
		Name:          item.Name,
		Status:        string(item.Status),
		MapURL:        item.MapURL,
		ClosedAt:      formatClosedAt(item.ClosedAt),
		Latitude:      item.Location.Latitude,
		Longitude:     item.Location.Longitude,
		PhotoURL:      item.Summary.PhotoURL,
		AverageRating: item.Summary.AverageRating,
		ReviewCount:   item.Summary.ReviewCount,
		CanMark:       item.CanMark,
		ViewerMark:    formatShopMark(item.ViewerMark),
		ViewerVisited: item.ViewerVisited,
	}, true
}

func parseMapBounds(w http.ResponseWriter, r *http.Request) (*domain.BoundingBox, bool) {
	q := r.URL.Query()
	rawSouth := strings.TrimSpace(q.Get("south"))
	rawWest := strings.TrimSpace(q.Get("west"))
	rawNorth := strings.TrimSpace(q.Get("north"))
	rawEast := strings.TrimSpace(q.Get("east"))

	if rawSouth == "" && rawWest == "" && rawNorth == "" && rawEast == "" {
		return nil, true
	}
	if rawSouth == "" || rawWest == "" || rawNorth == "" || rawEast == "" {
		writeErrorList(w, r, http.StatusUnprocessableEntity, msgMapBoundsInvalid)
		return nil, false
	}
	south, errS := strconv.ParseFloat(rawSouth, 64)
	west, errW := strconv.ParseFloat(rawWest, 64)
	north, errN := strconv.ParseFloat(rawNorth, 64)
	east, errE := strconv.ParseFloat(rawEast, 64)
	if errS != nil || errW != nil || errN != nil || errE != nil {
		writeErrorList(w, r, http.StatusUnprocessableEntity, msgMapBoundsInvalid)
		return nil, false
	}
	box, err := domain.NewBoundingBox(south, west, north, east)
	if err != nil {
		var vErr *domain.ValidationError
		if errors.As(err, &vErr) {
			writeValidation(w, r, vErr)
			return nil, false
		}
		writeErrorList(w, r, http.StatusUnprocessableEntity, msgMapBoundsInvalid)
		return nil, false
	}
	return &box, true
}

// handleListMapShops は GET /map/shops を処理し、座標つきの可視ショップを配列で返す。
func handleListMapShops(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bounds, ok := parseMapBounds(w, r)
		if !ok {
			return
		}
		list, err := shops.ListForMap(r.Context(), viewerPtr(r), r.URL.Query().Get("keyword"), bounds)
		if err != nil {
			log.Printf("shops: list map: %v", err)
			writeInternalError(w)
			return
		}
		resp := make([]mapShopResponse, 0, len(list))
		for _, item := range list {
			if mapped, hasCoords := newMapShopResponse(item); hasCoords {
				resp = append(resp, mapped)
			}
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type setShopMarkRequest struct {
	Mark string `json:"mark"`
}

type shopMarkStateResponse struct {
	ShopID        string  `json:"shop_id"`
	ViewerMark    *string `json:"viewer_mark"`
	ManualMark    *string `json:"manual_mark"`
	ViewerVisited bool    `json:"viewer_visited"`
}

func newShopMarkStateResponse(state usecase.ShopMarkState) shopMarkStateResponse {
	return shopMarkStateResponse{
		ShopID:        state.ShopID,
		ViewerMark:    formatShopMark(state.ViewerMark),
		ManualMark:    formatShopMark(state.ManualMark),
		ViewerVisited: state.ViewerVisited,
	}
}

// handleSetShopMark は PUT /shops/{id}/mark を処理し、「行った」または「行きたい」を保存する。
func handleSetShopMark(marks *usecase.ShopMarks) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		shopID, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		var req setShopMarkRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		state, err := marks.SetMark(r.Context(), viewer, shopID, req.Mark)
		if err != nil {
			writeShopModerationError(w, r, "set mark", err)
			return
		}
		writeJSON(w, http.StatusOK, newShopMarkStateResponse(state))
	}
}

// handleClearShopMark は DELETE /shops/{id}/mark を処理し、手動マークを解除する。
func handleClearShopMark(marks *usecase.ShopMarks) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		shopID, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		state, err := marks.ClearMark(r.Context(), viewer, shopID)
		if err != nil {
			writeShopModerationError(w, r, "clear mark", err)
			return
		}
		writeJSON(w, http.StatusOK, newShopMarkStateResponse(state))
	}
}

type userMapItemResponse struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Status          string   `json:"status"`
	MapURL          *string  `json:"map_url"`
	ClosedAt        *string  `json:"closed_at"`
	Latitude        *float64 `json:"latitude"`
	Longitude       *float64 `json:"longitude"`
	PhotoURL        *string  `json:"photo_url"`
	AverageRating   *float64 `json:"average_rating"`
	ReviewCount     int64    `json:"review_count"`
	VisitStatus     string   `json:"visit_status"`
	ManualMark      *string  `json:"manual_mark"`
	UserReviewCount int64    `json:"user_review_count"`
	UserAvgRating   *float64 `json:"user_avg_rating"`
	LastVisitedAt   *string  `json:"last_visited_at"`
	LatestReviewID  *string  `json:"latest_review_id"`
}

type userMapResponse struct {
	Shops          []userMapItemResponse `json:"shops"`
	VisitedCount   int                   `json:"visited_count"`
	WantToGoCount  *int                  `json:"want_to_go_count,omitempty"`
	PinnedCount    int                   `json:"pinned_count"`
	CanManageMarks bool                  `json:"can_manage_marks"`
}

// handleGetUserMap は GET /users/{id}/map を処理し、対象ユーザーのマイマップ一覧を返す。
func handleGetUserMap(marks *usecase.ShopMarks) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		targetID, ok := userIDPathValue(w, r)
		if !ok {
			return
		}
		userMap, err := marks.GetUserMap(r.Context(), viewerPtr(r), targetID)
		if err != nil {
			writeUserError(w, r, "get map", err)
			return
		}
		items := make([]userMapItemResponse, 0, len(userMap.Items))
		for _, item := range userMap.Items {
			lat, lng := formatCoordinates(item.Shop.Location)
			items = append(items, userMapItemResponse{
				ID:              item.Shop.ID,
				Name:            item.Shop.Name,
				Status:          string(item.Shop.Status),
				MapURL:          item.Shop.MapURL,
				ClosedAt:        formatClosedAt(item.Shop.ClosedAt),
				Latitude:        lat,
				Longitude:       lng,
				PhotoURL:        item.Summary.PhotoURL,
				AverageRating:   item.Summary.AverageRating,
				ReviewCount:     item.Summary.ReviewCount,
				VisitStatus:     string(item.Status),
				ManualMark:      formatShopMark(item.ManualMark),
				UserReviewCount: item.UserReviewCount,
				UserAvgRating:   item.UserAvgRating,
				LastVisitedAt:   formatClosedAt(item.LastVisitedAt),
				LatestReviewID:  item.LatestReviewID,
			})
		}
		writeJSON(w, http.StatusOK, userMapResponse{
			Shops:          items,
			VisitedCount:   userMap.VisitedCount,
			WantToGoCount:  userMap.WantToGoCount,
			PinnedCount:    userMap.PinnedCount,
			CanManageMarks: userMap.CanManageMarks,
		})
	}
}

type locationCandidateResponse struct {
	DisplayName string  `json:"display_name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

// handleSearchLocations は GET /locations/search?q=... を処理する。
func handleSearchLocations(locations *usecase.Locations) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		candidates, err := locations.Search(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			var vErr *domain.ValidationError
			if errors.As(err, &vErr) {
				writeValidation(w, r, vErr)
				return
			}
			log.Printf("locations: search: %v", err)
			writeInternalError(w)
			return
		}
		resp := make([]locationCandidateResponse, 0, len(candidates))
		for _, c := range candidates {
			resp = append(resp, locationCandidateResponse{
				DisplayName: c.DisplayName,
				Latitude:    c.Coordinates.Latitude,
				Longitude:   c.Coordinates.Longitude,
			})
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type resolveMapURLRequest struct {
	MapURL string `json:"map_url"`
}

type resolvedLocationResponse struct {
	Resolved  bool     `json:"resolved"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

// handleResolveMapURL は POST /locations/resolve-url を処理し、共有リンクから座標を抽出する。
func handleResolveMapURL(locations *usecase.Locations) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireViewer(w, r); !ok {
			return
		}
		var req resolveMapURLRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		coords, err := locations.ResolveURL(r.Context(), req.MapURL)
		if err != nil {
			var vErr *domain.ValidationError
			if errors.As(err, &vErr) {
				writeValidation(w, r, vErr)
				return
			}
			// 短縮 URL 先への一時的な通信失敗でも、画面には「自動取得できなかった」として 200 を返す。
			log.Printf("locations: resolve url: %v", err)
			writeJSON(w, http.StatusOK, resolvedLocationResponse{Resolved: false})
			return
		}
		lat, lng := formatCoordinates(coords)
		writeJSON(w, http.StatusOK, resolvedLocationResponse{
			Resolved:  coords != nil,
			Latitude:  lat,
			Longitude: lng,
		})
	}
}

func shopMarkRoutes(marks *usecase.ShopMarks, auth *usecase.Auth) []route {
	if marks == nil {
		return nil
	}
	return []route{
		{
			path: "/shops/{id}/mark",
			methods: map[string]http.HandlerFunc{
				http.MethodPut:    handleSetShopMark(marks),
				http.MethodDelete: handleClearShopMark(marks),
			},
			middleware: RequireAuth(auth),
		},
		{
			path:       "/users/{id}/map",
			methods:    map[string]http.HandlerFunc{http.MethodGet: handleGetUserMap(marks)},
			middleware: OptionalAuth(auth),
		},
	}
}

func locationRoutes(locations *usecase.Locations, auth *usecase.Auth) []route {
	if locations == nil {
		return nil
	}
	return []route{
		{
			path:       "/locations/search",
			methods:    map[string]http.HandlerFunc{http.MethodGet: handleSearchLocations(locations)},
			middleware: OptionalAuth(auth),
		},
		{
			path:       "/locations/resolve-url",
			methods:    map[string]http.HandlerFunc{http.MethodPost: handleResolveMapURL(locations)},
			middleware: RequireAuth(auth),
		},
	}
}
