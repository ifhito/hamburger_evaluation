package domain

import (
	"context"
	"strings"
	"time"
)

// ShopMark は利用者がショップに対して記録する訪問・ブックマーク状態である。
// storage では smallint(1=visited、2=want_to_go)として符号化され、対応づけは adapter 層が担う。
type ShopMark string

const (
	// ShopMarkVisited は「行った」記録を表す。
	ShopMarkVisited ShopMark = "visited"
	// ShopMarkWantToGo は「行きたい」ブックマークを表す(本人のみに公開)。
	ShopMarkWantToGo ShopMark = "want_to_go"
)

// ParseShopMark は API 入力の文字列を検証して ShopMark に変換する。
func ParseShopMark(raw string) (ShopMark, error) {
	switch ShopMark(strings.TrimSpace(raw)) {
	case ShopMarkVisited:
		return ShopMarkVisited, nil
	case ShopMarkWantToGo:
		return ShopMarkWantToGo, nil
	default:
		return "", NewValidationError(Msg(keyShopMarkInvalid))
	}
}

// EffectiveVisitStatus は、その利用者の有効なレビュー件数と手動マークから、地図上の実効ステータスを導出する。
// レビューを 1 件以上投稿しているショップは手動マークの有無に関わらず常に「行った(visited)」になる。
func EffectiveVisitStatus(userReviewCount int64, manualMark *ShopMark) *ShopMark {
	if userReviewCount > 0 {
		v := ShopMarkVisited
		return &v
	}
	if manualMark == nil {
		return nil
	}
	m := *manualMark
	return &m
}

// CanManageShopMarks は viewer が targetUserID のマイマップ記録を閲覧・編集できるか(本人かどうか)を返す。
func CanManageShopMarks(viewer *User, targetUserID string) bool {
	return viewer != nil && viewer.Manages(targetUserID)
}

// UserMapRawEntry は永続化層から読み取った、対象ユーザーのショップ 1 件分の訪問・レビュー・手動マーク情報である。
type UserMapRawEntry struct {
	Shop            Shop
	Summary         ShopSummary
	ManualMark      *ShopMark
	MarkedAt        *time.Time
	UserReviewCount int64
	UserRatingSum   int64
	LastVisitedAt   *time.Time
	LatestReviewID  *string
}

// UserMapItem は公開ルールとステータス導出を適用したあとのマイマップの 1 件である。
type UserMapItem struct {
	Shop            Shop
	Summary         ShopSummary
	Status          ShopMark
	ManualMark      *ShopMark
	UserReviewCount int64
	UserAvgRating   *float64
	LastVisitedAt   *time.Time
	LatestReviewID  *string
}

// UserMap はプロフィール画面に表示するマイマップの導出結果である。
// 他人・匿名の閲覧では「行った(visited)」のショップだけが含まれ、「行きたい(want_to_go)」は本人にだけ返る。
type UserMap struct {
	Items          []UserMapItem
	VisitedCount   int
	WantToGoCount  *int
	PinnedCount    int
	CanManageMarks bool
}

// BuildUserMap は対象ユーザーの生データに対して公開範囲ルールとステータス導出を適用し、UserMap を組み立てる。
func BuildUserMap(viewer *User, targetUserID string, raw []UserMapRawEntry) UserMap {
	canManage := CanManageShopMarks(viewer, targetUserID)
	items := make([]UserMapItem, 0, len(raw))
	visitedCount := 0
	wantCount := 0
	pinnedCount := 0

	for _, entry := range raw {
		eff := EffectiveVisitStatus(entry.UserReviewCount, entry.ManualMark)
		if eff == nil {
			continue
		}
		if *eff == ShopMarkWantToGo && !canManage {
			// 「行きたい」メモは本人のみに公開する。
			continue
		}
		var exposedManual *ShopMark
		if canManage && entry.ManualMark != nil {
			m := *entry.ManualMark
			exposedManual = &m
		}
		if *eff == ShopMarkVisited {
			visitedCount++
		} else if *eff == ShopMarkWantToGo {
			wantCount++
		}
		if entry.Shop.Location != nil {
			pinnedCount++
		}
		var userAvg *float64
		if entry.UserReviewCount > 0 {
			avg := RoundAverageRating(float64(entry.UserRatingSum) / float64(entry.UserReviewCount))
			userAvg = &avg
		}
		items = append(items, UserMapItem{
			Shop:            entry.Shop,
			Summary:         entry.Summary,
			Status:          *eff,
			ManualMark:      exposedManual,
			UserReviewCount: entry.UserReviewCount,
			UserAvgRating:   userAvg,
			LastVisitedAt:   entry.LastVisitedAt,
			LatestReviewID:  entry.LatestReviewID,
		})
	}

	var wantCountPtr *int
	if canManage {
		wantCountPtr = &wantCount
	}
	return UserMap{
		Items:          items,
		VisitedCount:   visitedCount,
		WantToGoCount:  wantCountPtr,
		PinnedCount:    pinnedCount,
		CanManageMarks: canManage,
	}
}

// ---- repository の契約(実装は adapter/repository) ----

// ShopMarkRepository は利用者のショップ記録(行った・行きたい)の書き込み契約である。
type ShopMarkRepository interface {
	// UpdateShopMark は userID と shopID の記録を作成または上書き保存する。
	UpdateShopMark(ctx context.Context, userID, shopID string, mark ShopMark) error
	// DiscardShopMark は userID と shopID の手動記録を消去する(存在しなければ何もしない)。
	DiscardShopMark(ctx context.Context, userID, shopID string) error
}

// ---- 書き込みオブジェクト(repository を呼ぶのは domain のコードだけ) ----

// ShopMarks はショップ記録集約の書き込みオブジェクトである。
type ShopMarks struct {
	repo ShopMarkRepository
}

// NewShopMarks は repo を使う ShopMarks を返す。
func NewShopMarks(repo ShopMarkRepository) *ShopMarks {
	return &ShopMarks{repo: repo}
}

// Set は利用者のショップ記録を保存する。
func (m *ShopMarks) Set(ctx context.Context, userID, shopID string, mark ShopMark) error {
	return m.repo.UpdateShopMark(ctx, userID, shopID, mark)
}

// Clear は利用者のショップ手動記録を消去する。
func (m *ShopMarks) Clear(ctx context.Context, userID, shopID string) error {
	return m.repo.DiscardShopMark(ctx, userID, shopID)
}
