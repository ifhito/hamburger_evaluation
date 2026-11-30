package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/usecase"
)

// msgForbidden は、権限を持たない認証済みの viewer に返す Rails-parity の 403 body である。
var msgForbidden = apiMsg(keyForbidden)

// shopParamsRequest は POST /shops と PUT /admin/shops/{id} の
// {"shop":{"name":...,"map_url":...}} ラッパーである。wrapper や name が欠けている場合は
// "" にデコードされ、domain はそれを blank として拒否する。400 ではなく
// Rails-parity の 422 になる。map_url も同様に、欠けていれば "" になり、
// domain.ValidateMapURL がそれを「リンクなし」として扱う。
type shopParamsRequest struct {
	Shop struct {
		Name          string   `json:"name"`
		MapURL        string   `json:"map_url"`
		Latitude      *float64 `json:"latitude"`
		Longitude     *float64 `json:"longitude"`
		ClearLocation bool     `json:"clear_location"`
	} `json:"shop"`
}

// rejectShopRequest は POST /admin/shops/{id}/reject の body である。
// note はトップレベルのキー（"shop" の下にネストされない）で任意であり、
// body 全体が存在しなくてもよい。
type rejectShopRequest struct {
	ModerationNote *string `json:"moderation_note"`
}

// adminShopResponse は shop の投稿/moderation の payload である。id、name、
// status、moderation_note、creator を持ち、reviews は持たない。
type adminShopResponse struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Status         string           `json:"status"`
	ModerationNote *string          `json:"moderation_note"`
	MapURL         *string          `json:"map_url"`
	Latitude       *float64         `json:"latitude,omitempty"`
	Longitude      *float64         `json:"longitude,omitempty"`
	ClosedAt       *string          `json:"closed_at"`
	Creator        *userRefResponse `json:"creator"`
	// CanApprove・CanReject は、承認・却下の操作を画面が提示してよいか（domain が判断する）。
	CanApprove bool `json:"can_approve"`
	CanReject  bool `json:"can_reject"`
	// CanClose・CanReopen は、閉業・再開の操作を画面が提示してよいか（domain が判断する。
	// approve/reject と違い、usecase がこの遷移を実際に強制する）。
	CanClose  bool `json:"can_close"`
	CanReopen bool `json:"can_reopen"`
}

func newAdminShopResponse(detail domain.ShopDetail) adminShopResponse {
	lat, lng := formatCoordinates(detail.Location)
	return adminShopResponse{
		ID:             detail.ID,
		Name:           detail.Name,
		Status:         string(detail.Status),
		ModerationNote: detail.ModerationNote,
		MapURL:         detail.MapURL,
		Latitude:       lat,
		Longitude:      lng,
		ClosedAt:       formatClosedAt(detail.ClosedAt),
		Creator:        newUserRefResponse(detail.Creator),
		CanApprove:     detail.Shop.CanBeApproved(),
		CanReject:      detail.Shop.CanBeRejected(),
		CanClose:       detail.Shop.CanBeClosed(),
		CanReopen:      detail.Shop.CanBeReopened(),
	}
}

// requireViewer は RequireAuth が context に格納した viewer を返す。false の
// 分岐は配線のバグ（RequireAuth なしで登録された route）を表し、500 を返す
// ことで、そのバグが匿名リクエストとして黙って通用しないようにする。
func requireViewer(w http.ResponseWriter, r *http.Request) (domain.User, bool) {
	viewer, ok := ViewerFrom(r.Context())
	if !ok {
		log.Printf("handler: %s %s: no viewer in context (route missing RequireAuth?)", r.Method, r.URL.Path)
		writeInternalError(w)
	}
	return viewer, ok
}

// shopIDPathValue は {id} の path value を取り出す。false は統一された
// shop の 404 が既に書き込まれたことを意味する（UUID の正規形でない id は
// 存在しない shop とまったく同じに見える。既存の GET /shops/{id} の規約）。
// 形式の判定は domain.IsUUID が持つ。
func shopIDPathValue(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !domain.IsUUID(id) {
		writeError(w, r, http.StatusNotFound, msgShopNotFound)
		return "", false
	}
	return id, true
}

// writeShopModerationError は、shop の投稿/moderation の usecase のエラーを
// HTTP に対応させる：認可（usecase で決定し、ここでは決して決めない）は
// 403、存在しない shop は統一された 404、validation は 422、それ以外は
// 500 である。
func writeShopModerationError(w http.ResponseWriter, r *http.Request, op string, err error) {
	var vErr *domain.ValidationError
	switch {
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, r, http.StatusForbidden, msgForbidden)
	case errors.Is(err, domain.ErrShopNotFound):
		writeError(w, r, http.StatusNotFound, msgShopNotFound)
	case errors.As(err, &vErr):
		writeValidation(w, r, vErr)
	default:
		log.Printf("shops: %s: %v", op, err)
		writeInternalError(w)
	}
}

// handleCreateShop は RequireAuth の背後で POST /shops を処理する：作成された
// （pending の）shop とその creator を伴う 201、name が blank の場合は 422。
func handleCreateShop(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		var req shopParamsRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		detail, err := shops.CreateWithLocation(r.Context(), viewer, req.Shop.Name, req.Shop.MapURL, req.Shop.Latitude, req.Shop.Longitude)
		if err != nil {
			writeShopModerationError(w, r, "create", err)
			return
		}
		writeJSON(w, http.StatusCreated, newAdminShopResponse(detail))
	}
}

// handleAdminListShops は GET /admin/shops を処理する：すべての shop の
// トップレベルの配列で、新しい順に並び、任意で ?status= により絞り込まれる。
// page / per_page でページングし、X-Has-More で次ページの有無を返す。
func handleAdminListShops(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		page, perPage, ok := pageParams(w, r)
		if !ok {
			return
		}
		list, hasMore, err := shops.AdminList(r.Context(), viewer, r.URL.Query().Get("status"), page, perPage)
		if err != nil {
			writeShopModerationError(w, r, "admin list", err)
			return
		}
		resp := make([]adminShopResponse, 0, len(list)) // nil ではない：[] として marshal される
		for _, detail := range list {
			resp = append(resp, newAdminShopResponse(detail))
		}
		setHasMore(w, hasMore)
		writeJSON(w, http.StatusOK, resp)
	}
}

// handleAdminUpdateShop は PUT /admin/shops/{id} を処理し、shop の名前と任意の地図リンクを変更する。
func handleAdminUpdateShop(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		id, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		var req shopParamsRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		detail, err := shops.AdminUpdateDetails(r.Context(), viewer, id, req.Shop.Name, req.Shop.MapURL, req.Shop.Latitude, req.Shop.Longitude, req.Shop.ClearLocation)
		if err != nil {
			writeShopModerationError(w, r, "admin update", err)
			return
		}
		writeJSON(w, http.StatusOK, newAdminShopResponse(detail))
	}
}

// handleApproveShop は POST /admin/shops/{id}/approve を処理する。リクエスト
// の body は意図的に無視する。この遷移は入力を取らない。
func handleApproveShop(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		id, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		detail, err := shops.Approve(r.Context(), viewer, id)
		if err != nil {
			writeShopModerationError(w, r, "approve", err)
			return
		}
		writeJSON(w, http.StatusOK, newAdminShopResponse(detail))
	}
}

// handleRejectShop は POST /admin/shops/{id}/reject を処理する。body（および
// その moderation_note）は任意であり、body が空の場合は null の note で
// reject する。
func handleRejectShop(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		id, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		var req rejectShopRequest
		if !decodeOptionalJSON(w, r, &req) {
			return
		}
		detail, err := shops.Reject(r.Context(), viewer, id, req.ModerationNote)
		if err != nil {
			writeShopModerationError(w, r, "reject", err)
			return
		}
		writeJSON(w, http.StatusOK, newAdminShopResponse(detail))
	}
}

// handleCloseShop は POST /admin/shops/{id}/close を処理する。リクエストの body は
// 意図的に無視する。この遷移は入力を取らない。active でない、またはすでに閉業した
// shop への要求は、usecase が 422 を返す。
func handleCloseShop(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		id, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		detail, err := shops.Close(r.Context(), viewer, id)
		if err != nil {
			writeShopModerationError(w, r, "close", err)
			return
		}
		writeJSON(w, http.StatusOK, newAdminShopResponse(detail))
	}
}

// handleReopenShop は POST /admin/shops/{id}/reopen を処理する。リクエストの body は
// 意図的に無視する。閉業していない shop への要求は、usecase が 422 を返す。
func handleReopenShop(shops *usecase.Shops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := requireViewer(w, r)
		if !ok {
			return
		}
		id, ok := shopIDPathValue(w, r)
		if !ok {
			return
		}
		detail, err := shops.Reopen(r.Context(), viewer, id)
		if err != nil {
			writeShopModerationError(w, r, "reopen", err)
			return
		}
		writeJSON(w, http.StatusOK, newAdminShopResponse(detail))
	}
}
