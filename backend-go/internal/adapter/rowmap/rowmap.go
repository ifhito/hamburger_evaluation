// Package rowmap は、sqlc の行（sqlcgen）と domain のエンティティとの間の
// 写像を 1 か所にまとめる。読み取りの adapter/query と書き込みの
// adapter/repository の両方が同じ写像を使うので、片方だけがずれることを防ぐ。
//
// import してよいのは sqlcgen、domain、pgx（pgtype）だけである。adapter/query や
// adapter/repository を import してはならない（循環になる）。
package rowmap

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/repository/sqlcgen"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// ShopStatusCode は domain.ShopStatus を smallint の保存用コードにエンコードする。
// Shop の逆である。この対応づけが adapter の外に出ることはない。
func ShopStatusCode(status domain.ShopStatus) (int16, error) {
	switch status {
	case domain.ShopStatusPending:
		return 0, nil
	case domain.ShopStatusActive:
		return 1, nil
	case domain.ShopStatusRejected:
		return 2, nil
	default:
		// 呼び出し側が domain の定数からしか status を作らない限り到達
		// しない。ゴミを永続化する代わりに fail loudly する。
		return 0, fmt.Errorf("unknown shop status %q", status)
	}
}

// Shop は sqlc の shop のカラムを domain のエンティティに変換し、
// smallint の status をデコードする（0=pending、1=active、2=rejected）。
func Shop(id string, name string, status int16, note pgtype.Text, mapURL pgtype.Text, creatorID *string, closedAt pgtype.Timestamptz) (domain.Shop, error) {
	shop := domain.Shop{ID: id, Name: name, ClosedAt: ClosedAt(closedAt)}
	switch status {
	case 0:
		shop.Status = domain.ShopStatusPending
	case 1:
		shop.Status = domain.ShopStatusActive
	case 2:
		shop.Status = domain.ShopStatusRejected
	default:
		// CHECK 制約が保たれている限り到達しない。保たれていなければ
		// fail loudly する。
		return domain.Shop{}, fmt.Errorf("shop %s: unknown status code %d", id, status)
	}
	if note.Valid {
		n := note.String
		shop.ModerationNote = &n
	}
	if mapURL.Valid {
		u := mapURL.String
		shop.MapURL = &u
	}
	shop.CreatorID = creatorID
	return shop, nil
}

// Coordinates は、sqlc の NULL 許容な緯度・経度列を domain.Coordinates に変換する。
func Coordinates(latitude, longitude pgtype.Float8) *domain.Coordinates {
	if !latitude.Valid || !longitude.Valid {
		return nil
	}
	return &domain.Coordinates{
		Latitude:  latitude.Float64,
		Longitude: longitude.Float64,
	}
}

// ShopWithLocation は、座標つきの shop 行を domain.Shop に変換する。
func ShopWithLocation(id string, name string, status int16, note pgtype.Text, mapURL pgtype.Text, latitude, longitude pgtype.Float8, creatorID *string, closedAt pgtype.Timestamptz) (domain.Shop, error) {
	shop, err := Shop(id, name, status, note, mapURL, creatorID, closedAt)
	if err != nil {
		return domain.Shop{}, err
	}
	shop.Location = Coordinates(latitude, longitude)
	return shop, nil
}

// ShopMarkCode は domain.ShopMark を smallint の保存用コード(1=visited、2=want_to_go)に変換する。
func ShopMarkCode(mark domain.ShopMark) (int16, error) {
	switch mark {
	case domain.ShopMarkVisited:
		return 1, nil
	case domain.ShopMarkWantToGo:
		return 2, nil
	default:
		return 0, fmt.Errorf("unknown shop mark %q", mark)
	}
}

// ShopMark は smallint の保存用コード(0=未記録、1=visited、2=want_to_go)を *domain.ShopMark に変換する。
func ShopMark(code int16) (*domain.ShopMark, error) {
	switch code {
	case 0:
		return nil, nil
	case 1:
		m := domain.ShopMarkVisited
		return &m, nil
	case 2:
		m := domain.ShopMarkWantToGo
		return &m, nil
	default:
		return nil, fmt.Errorf("unknown shop mark code %d", code)
	}
}

// NullableShopMark は NULL 許容な smallint 列を *domain.ShopMark に変換する。
func NullableShopMark(code pgtype.Int2) (*domain.ShopMark, error) {
	if !code.Valid {
		return nil, nil
	}
	return ShopMark(code.Int16)
}

// ShopReviewBurger は、stats つき burger の sqlc のカラムを domain の
// ペイロードに変換する。stats のカラムは LEFT JOIN 由来で NULL になりうる。
func ShopReviewBurger(id string, name string, averageRating pgtype.Float8, reviewCount pgtype.Int8, weightedScore, confidence pgtype.Float8) domain.ShopReviewBurger {
	return domain.ShopReviewBurger{
		ID:   id,
		Name: name,
		// stats 行がまだ存在しないことがある。その場合はゼロ値になる。
		AverageRating: averageRating.Float64,
		ReviewCount:   reviewCount.Int64,
		WeightedScore: weightedScore.Float64,
		Confidence:    confidence.Float64,
	}
}

// User は sqlc の行を domain のエンティティに変換し、password digest
// と、ストレージ専用のカラムを落とす。
func User(row sqlcgen.User) domain.User {
	return SessionUser(row.ID, row.Username, row.Bio, row.Email, row.Admin)
}

// SessionUser は、ユーザーの基本列から domain.User を組み立てる。UserQuery と UserSessionQuery の両方が共有する。
func SessionUser(id, username, bio, email string, admin bool) domain.User {
	return domain.User{
		ID:       id,
		Username: username,
		Bio:      bio,
		Email:    email,
		Admin:    admin,
	}
}

// UserIdentity は、sqlc の user_identities の行を domain.UserIdentity に変換する。
func UserIdentity(row sqlcgen.UserIdentity) domain.UserIdentity {
	return domain.UserIdentity{
		ID:             row.ID,
		UserID:         row.UserID,
		Provider:       row.Provider,
		ProviderUserID: row.ProviderUserID,
		Email:          row.Email,
		CreatedAt:      row.CreatedAt.Time,
	}
}

// VisitedAt は sqlc の date 列(NULL 許容)を、domain の実食日(*time.Time。日付のみ、UTC の深夜 0 時)に
// 変換する。query と repository の両方が使う。
func VisitedAt(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

// ClosedAt は sqlc の timestamptz 列(NULL 許容)を、domain の閉業した時刻(*time.Time。
// nil = 営業中)に変換する。query と repository の両方が使う。
func ClosedAt(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// ShopSummary は、ショップに LEFT JOIN した集計の列(shop_stats。まだ集計されていないショップは、件数 0・
// 平均と写真は NULL)を、domain.ShopSummary にする。写真の URL は、usecase が写真の保存先を介して導く。
func ShopSummary(reviewCount int64, averageRating pgtype.Float8, photoKey pgtype.Text) domain.ShopSummary {
	summary := domain.ShopSummary{ReviewCount: reviewCount}
	if averageRating.Valid {
		average := averageRating.Float64
		summary.AverageRating = &average
	}
	if photoKey.Valid {
		key := photoKey.String
		summary.PhotoKey = &key
	}
	return summary
}
