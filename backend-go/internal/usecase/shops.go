package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// ShopSort は GET /shops の並び順を選ぶクエリ整形用の値である。ゼロ値(空文字)は既定の
// 店名順で、newest は新着順、rating は平均評価順を表す。handler が query 文字列から作る。
// これは業務の規則ではなく(検証も権限判断もない)、並び方を選ぶだけの値なので domain には
// 置かない(usecase.ReviewListFilter と同じ位置づけ)。
type ShopSort string

// ShopSortNewest は作成日時降順・id降順の新着順を指定する。
const ShopSortNewest ShopSort = "newest"

// ShopSortRating は平均評価降順を指定し、未評価の店舗を最後に並べる。
const ShopSortRating ShopSort = "rating"

// DefaultMapShopLimit は地図検索で 1 回に返すピンの最大件数である。
const DefaultMapShopLimit int32 = 300

// ShopQuery は shops 向けの consumer 側の読み取りの契約である。
// 実装は visibility の記述子を SQL のパラメータに変換し（ルール自体は
// domain.ShopVisibility にある）、smallint の status のエンコードを自分の
// 内部に留め、id に一致する shop がないときは（wrap された）
// domain.ErrShopNotFound を返す。読み取り専用で、書き込みのメソッドは
// 置かない（書き込みは domain.Shops を通す）。
type ShopQuery interface {
	ListShops(ctx context.Context, vis domain.ShopVisibility, keyword string, sort ShopSort, limit, offset int32) ([]domain.ShopListing, bool, error)
	GetShopWithCreator(ctx context.Context, id string) (domain.ShopDetail, error)
	ListShopReviews(ctx context.Context, shopID string) ([]domain.ShopReview, error)
	ListShopsForModeration(ctx context.Context, status *domain.ShopStatus, limit, offset int32) ([]domain.ShopDetail, bool, error)
}

// ShopMapQuery は地図検索と座標未解決ショップ取得のための読み取り契約である。
type ShopMapQuery interface {
	ListMapShops(ctx context.Context, vis domain.ShopVisibility, markUserID *string, keyword string, bounds *domain.BoundingBox, limit int32) ([]domain.ShopListing, error)
	ListUnresolvedShopLocations(ctx context.Context, limit int32) ([]domain.Shop, error)
}

// MapURLResolver は短縮 URL などの地図リンクから緯度・経度を解決する外部ポートである。
type MapURLResolver interface {
	ResolveMapURL(ctx context.Context, rawURL string) (*domain.Coordinates, error)
}

// ShopsOption は NewShops の省略可能な設定である。
type ShopsOption func(*Shops)

// WithShopMapQuery は地図検索クエリを設定する。
func WithShopMapQuery(q ShopMapQuery) ShopsOption {
	return func(s *Shops) { s.mapQuery = q }
}

// WithShopVisitQuery はショップ詳細に閲覧者の訪問状態を添える読み取りクエリを設定する。
func WithShopVisitQuery(q ShopMarkQuery) ShopsOption {
	return func(s *Shops) { s.visitQuery = q }
}

// WithMapURLResolver は地図リンクからの座標自動解決を設定する。
func WithMapURLResolver(r MapURLResolver) ShopsOption {
	return func(s *Shops) { s.resolver = r }
}

// Shops は shop の use case を実装する。公開の一覧と詳細、地図検索、ユーザーによる
// 投稿、そして admin による moderation である。読み取りは query、書き込みは
// domain の書き込みオブジェクト（domain.Shops）だけを通し、repository には依存しない。
type Shops struct {
	query      ShopQuery
	mapQuery   ShopMapQuery
	visitQuery ShopMarkQuery
	resolver   MapURLResolver
	shops      *domain.Shops
	photos     PhotoURLs
}

// NewShops は shop の use case を配線する。photos(ショップの写真のキーを公開 URL に直す写真の保存先)は
// non-nil でなければならない。
func NewShops(query ShopQuery, shops *domain.Shops, photos PhotoURLs, opts ...ShopsOption) *Shops {
	if photos == nil {
		panic("usecase.NewShops: nil PhotoURLs")
	}
	s := &Shops{query: query, shops: shops, photos: photos}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// withPhotoURL は、集計の写真のキーを公開 URL に直す(写真がないときは nil)。
func (s *Shops) withPhotoURL(summary domain.ShopSummary) domain.ShopSummary {
	if summary.PhotoKey != nil {
		url := s.photos.URL(*summary.PhotoKey)
		summary.PhotoURL = &url
	}
	return summary
}

// List は、viewer（nil = 匿名）から見える shop のうち keyword に一致する
// ものを、sort の並び順でページネーションして返す。
func (s *Shops) List(ctx context.Context, viewer *domain.User, keyword string, sort ShopSort, page, perPage int) ([]domain.ShopListing, bool, error) {
	limit, offset := clampPage(page, perPage)
	listings, hasMore, err := s.query.ListShops(ctx, domain.ShopVisibilityFor(viewer), keyword, sort, limit, offset)
	if err != nil {
		return nil, false, fmt.Errorf("list shops: %w", err)
	}
	for i := range listings {
		listings[i].Summary = s.withPhotoURL(listings[i].Summary)
	}
	return listings, hasMore, nil
}

// ListForMap は、座標を持つ可視のショップを表示範囲とキーワードで絞り込んで返す。
func (s *Shops) ListForMap(ctx context.Context, viewer *domain.User, keyword string, bounds *domain.BoundingBox) ([]domain.ShopListing, error) {
	if s.mapQuery == nil {
		return []domain.ShopListing{}, nil
	}
	var markUserID *string
	if viewer != nil {
		id := viewer.ID
		markUserID = &id
	}
	listings, err := s.mapQuery.ListMapShops(ctx, domain.ShopVisibilityFor(viewer), markUserID, keyword, bounds, DefaultMapShopLimit)
	if err != nil {
		return nil, fmt.Errorf("list map shops: %w", err)
	}
	for i := range listings {
		listings[i].Summary = s.withPhotoURL(listings[i].Summary)
		listings[i].CanMark = listings[i].Shop.CanBeMarkedByViewer(viewer)
	}
	return listings, nil
}

// Get は、viewer が見てよいときに shop の詳細（creator と review を含む）を返す。
func (s *Shops) Get(ctx context.Context, viewer *domain.User, id string) (domain.ShopDetail, error) {
	detail, err := s.query.GetShopWithCreator(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("get shop: %w", err)
	}
	if !domain.ShopVisibilityFor(viewer).CanView(detail.Shop) {
		return domain.ShopDetail{}, domain.ErrShopNotFound
	}
	reviews, err := s.query.ListShopReviews(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("list shop reviews: %w", err)
	}
	for i := range reviews {
		if reviews[i].PhotoKey != nil {
			url := s.photos.URL(*reviews[i].PhotoKey)
			reviews[i].PhotoURL = &url
		}
	}
	detail.Reviews = reviews
	detail.CanReview = detail.CanBeReviewedByViewer(viewer)
	detail.Summary = s.withPhotoURL(detail.Summary)

	if s.visitQuery != nil {
		detail.CanMark = detail.Shop.CanBeMarkedByViewer(viewer)
		if viewer != nil {
			reviewCount, manualMark, err := s.visitQuery.GetViewerShopVisitState(ctx, viewer.ID, id)
			if err != nil {
				return domain.ShopDetail{}, fmt.Errorf("get viewer shop visit state: %w", err)
			}
			eff := domain.EffectiveVisitStatus(reviewCount, manualMark)
			detail.ViewerMark = eff
			detail.ViewerVisited = eff != nil && *eff == domain.ShopMarkVisited
		}
	}
	return detail, nil
}

// Create は viewer に代わって新しい shop を投稿する。
func (s *Shops) Create(ctx context.Context, viewer domain.User, name string, mapURL string) (domain.ShopDetail, error) {
	return s.CreateWithLocation(ctx, viewer, name, mapURL, nil, nil)
}

// CreateWithLocation は任意の緯度・経度(または地図リンクからの自動抽出)つきで新しい shop を投稿する。
func (s *Shops) CreateWithLocation(ctx context.Context, viewer domain.User, name string, mapURL string, latitude, longitude *float64) (domain.ShopDetail, error) {
	shop, err := domain.NewShopSubmission(name, viewer.ID, mapURL)
	if err != nil {
		return domain.ShopDetail{}, err
	}
	explicitLoc, err := domain.ValidateOptionalCoordinates(latitude, longitude)
	if err != nil {
		return domain.ShopDetail{}, err
	}
	now := time.Now().UTC()
	if explicitLoc != nil {
		shop = shop.WithLocation(explicitLoc).WithLocationCheckedAt(&now)
	} else if shop.Location != nil {
		shop = shop.WithLocationCheckedAt(&now)
	} else if shop.MapURL != nil && s.resolver != nil {
		resolveCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		resolved, resolveErr := s.resolver.ResolveMapURL(resolveCtx, *shop.MapURL)
		cancel()
		if resolveErr == nil {
			// 座標が取れた場合も、URL自体に座標が含まれないと確定した場合(nil, nil)も確認済み時刻を記録する。
			// 一時的な通信失敗(resolveErr != nil)のときだけ nil のまま残し、バックグラウンドワーカーに委ねる。
			shop = shop.WithLocation(resolved).WithLocationCheckedAt(&now)
		}
	}
	created, err := s.shops.Create(ctx, shop)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("create shop: %w", err)
	}
	return domain.ShopDetail{
		Shop:    created,
		Creator: &domain.UserRef{ID: viewer.ID, Username: viewer.Username},
	}, nil
}

// AdminList は moderation 画面向けに shop を新しい順でページングして返し、
// API の status 文字列で任意に絞り込む。
func (s *Shops) AdminList(ctx context.Context, viewer domain.User, status string, page, perPage int) ([]domain.ShopDetail, bool, error) {
	if !viewer.CanModerate() {
		return nil, false, domain.ErrForbidden
	}
	var filter *domain.ShopStatus
	if status != "" {
		switch st := domain.ShopStatus(status); st {
		case domain.ShopStatusPending, domain.ShopStatusActive, domain.ShopStatusRejected:
			filter = &st
		default:
			return []domain.ShopDetail{}, false, nil
		}
	}
	limit, offset := clampPage(page, perPage)
	shops, hasMore, err := s.query.ListShopsForModeration(ctx, filter, limit, offset)
	if err != nil {
		return nil, false, fmt.Errorf("admin list shops: %w", err)
	}
	return shops, hasMore, nil
}

// AdminUpdateName は shop の名前(と地図リンク)を変更する。
func (s *Shops) AdminUpdateName(ctx context.Context, viewer domain.User, id string, name string, mapURL string) (domain.ShopDetail, error) {
	if !viewer.CanModerate() {
		return domain.ShopDetail{}, domain.ErrForbidden
	}
	if err := domain.ValidateShopName(name); err != nil {
		return domain.ShopDetail{}, err
	}
	normalizedMapURL, err := domain.ValidateMapURL(mapURL)
	if err != nil {
		return domain.ShopDetail{}, err
	}
	detail, err := s.query.GetShopWithCreator(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("admin update shop name: %w", err)
	}
	updated, err := s.shops.UpdateName(ctx, id, name, normalizedMapURL)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("admin update shop name: %w", err)
	}
	detail.Shop = updated
	return detail, nil
}

// AdminUpdateDetails は管理画面からのショップ編集(名前・地図リンク・座標の指定または消去)を処理する。
func (s *Shops) AdminUpdateDetails(ctx context.Context, viewer domain.User, id string, name string, mapURL string, latitude, longitude *float64, clearLocation bool) (domain.ShopDetail, error) {
	if !viewer.CanModerate() {
		return domain.ShopDetail{}, domain.ErrForbidden
	}
	if err := domain.ValidateShopName(name); err != nil {
		return domain.ShopDetail{}, err
	}
	normalizedMapURL, err := domain.ValidateMapURL(mapURL)
	if err != nil {
		return domain.ShopDetail{}, err
	}
	var explicitLoc *domain.Coordinates
	if !clearLocation {
		explicitLoc, err = domain.ValidateOptionalCoordinates(latitude, longitude)
		if err != nil {
			return domain.ShopDetail{}, err
		}
	}
	detail, err := s.query.GetShopWithCreator(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("admin update shop details: %w", err)
	}

	now := time.Now().UTC()
	nextLoc := detail.Location
	var nextCheckedAt *time.Time = &now

	switch {
	case clearLocation:
		nextLoc = nil
	case explicitLoc != nil:
		nextLoc = explicitLoc
	case normalizedMapURL != nil && (detail.MapURL == nil || *detail.MapURL != *normalizedMapURL || detail.Location == nil):
		if extracted := domain.ExtractCoordinatesFromMapURL(*normalizedMapURL); extracted != nil {
			nextLoc = extracted
		} else if s.resolver != nil {
			resolveCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			resolved, resolveErr := s.resolver.ResolveMapURL(resolveCtx, *normalizedMapURL)
			cancel()
			if resolveErr == nil {
				nextLoc = resolved
			} else {
				// 一時的な通信エラーのときだけ未確認に戻し、バックグラウンドワーカーに再試行を任せる
				nextCheckedAt = nil
			}
		} else {
			nextCheckedAt = nil
		}
	}

	updated, err := s.shops.UpdateDetails(ctx, id, name, normalizedMapURL, nextLoc, nextCheckedAt)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("admin update shop details: %w", err)
	}
	detail.Shop = updated
	return detail, nil
}

// Approve は shop を activate し、moderation note を消去して公開して見えるようにする。
func (s *Shops) Approve(ctx context.Context, viewer domain.User, id string) (domain.ShopDetail, error) {
	if !viewer.CanModerate() {
		return domain.ShopDetail{}, domain.ErrForbidden
	}
	return s.moderate(ctx, id, domain.Shop.Approve)
}

// Reject は、任意の moderation note つきで shop を reject し、公開の一覧から隠す。
func (s *Shops) Reject(ctx context.Context, viewer domain.User, id string, note *string) (domain.ShopDetail, error) {
	if !viewer.CanModerate() {
		return domain.ShopDetail{}, domain.ErrForbidden
	}
	if err := domain.ValidateModerationNote(note); err != nil {
		return domain.ShopDetail{}, err
	}
	return s.moderate(ctx, id, func(shop domain.Shop) domain.Shop {
		return shop.Reject(note)
	})
}

// Close は active でまだ閉業していない shop を閉業にする（closed_at を今にする）。
func (s *Shops) Close(ctx context.Context, viewer domain.User, id string) (domain.ShopDetail, error) {
	if !viewer.CanModerate() {
		return domain.ShopDetail{}, domain.ErrForbidden
	}
	detail, err := s.query.GetShopWithCreator(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("close shop: %w", err)
	}
	if !detail.Shop.CanBeClosed() {
		return domain.ShopDetail{}, domain.NewValidationError(domain.MsgShopCannotClose)
	}
	closed := detail.Shop.Close(time.Now().UTC())
	updated, err := s.shops.UpdateClosedAt(ctx, id, closed.ClosedAt)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("close shop: %w", err)
	}
	detail.Shop = updated
	return detail, nil
}

// Reopen は閉業した shop の閉業を解く（closed_at を null に戻す）。
func (s *Shops) Reopen(ctx context.Context, viewer domain.User, id string) (domain.ShopDetail, error) {
	if !viewer.CanModerate() {
		return domain.ShopDetail{}, domain.ErrForbidden
	}
	detail, err := s.query.GetShopWithCreator(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("reopen shop: %w", err)
	}
	if !detail.Shop.CanBeReopened() {
		return domain.ShopDetail{}, domain.NewValidationError(domain.MsgShopCannotReopen)
	}
	reopened := detail.Shop.Reopen()
	updated, err := s.shops.UpdateClosedAt(ctx, id, reopened.ClosedAt)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("reopen shop: %w", err)
	}
	detail.Shop = updated
	return detail, nil
}

// moderate は status 遷移に共通のフローである。
func (s *Shops) moderate(ctx context.Context, id string, transition func(domain.Shop) domain.Shop) (domain.ShopDetail, error) {
	detail, err := s.query.GetShopWithCreator(ctx, id)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("moderate shop: %w", err)
	}
	next := transition(detail.Shop)
	updated, err := s.shops.UpdateStatus(ctx, id, next.Status, next.ModerationNote)
	if err != nil {
		return domain.ShopDetail{}, fmt.Errorf("moderate shop: %w", err)
	}
	detail.Shop = updated
	return detail, nil
}
