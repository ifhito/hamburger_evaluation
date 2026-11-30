package domain

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// ShopStatus は API 向けの shop status 文字列である。storage では smallint
// として符号化され、その対応付けは repository/domain の境界に置かれる。
type ShopStatus string

const (
	ShopStatusPending  ShopStatus = "pending"
	ShopStatusActive   ShopStatus = "active"
	ShopStatusRejected ShopStatus = "rejected"
)

// Shop は shop の domain 表現である。
type Shop struct {
	// ID は UUID の正規形（小文字・ハイフン区切り）である。DB が生成し、形式の判定は IsUUID が持つ。
	ID             string
	Name           string
	Status         ShopStatus
	ModerationNote *string
	// MapURL は、地図へのリンク(Google Maps の共有 URL など)である。任意で、設定されていなければ nil。
	MapURL *string
	// Location は、地図上にピンを表示するための緯度・経度である。未設定なら nil。
	Location *Coordinates
	// LocationCheckedAt は、座標の設定または地図リンクからの自動取得を試行し終えた時刻である。
	LocationCheckedAt *time.Time
	CreatorID         *string
	// ClosedAt は閉業のフラグである（nil = 営業中、非 nil = 閉業した時刻）。moderation の
	// status（pending/active/rejected）とは独立の状態で、閉業した shop は、status や
	// viewer に関わらず review を受け付けない（CanBeReviewedBy）。
	ClosedAt *time.Time
}

// MaxShopNameChars はショップ名の文字数の上限（Unicode のコードポイント数）である。
// DB の CHECK 制約 shops_name_max_length（000002_create_shops）と同じ値でなければならない。
// 食い違いは db/migrations_test.go が検出する。変えるときは、この定数と、該当する CREATE TABLE の CHECK の両方を直す
// （実運用に入ったあとは、新しいマイグレーションで直す）。
const MaxShopNameChars = 100

// ValidateShopName は、shop 名に対して Rails の presence validation を強制
// する。空またはホワイトスペースのみの名前は、Rails の full message そのまま
// を *ValidationError に入れて返す。名前が MaxShopNameChars 文字を超えるときも拒否される。
func ValidateShopName(name string) error {
	if strings.TrimSpace(name) == "" {
		return NewValidationError(Msg(keyShopNameBlank))
	}
	if exceedsChars(name, MaxShopNameChars) {
		return NewValidationError(Msg(keyShopNameTooLong, MaxShopNameChars))
	}
	return nil
}

// MaxModerationNoteChars は管理者の却下メモの文字数の上限（Unicode のコードポイント数）である。
// DB の CHECK 制約 shops_moderation_note_max_length（000002_create_shops）と同じ値でなければならない。
// 食い違いは db/migrations_test.go が検出する。変えるときは、この定数と、該当する CREATE TABLE の CHECK の両方を直す
// （実運用に入ったあとは、新しいマイグレーションで直す）。
const MaxModerationNoteChars = 500

// ValidateModerationNote は、reject 時の任意の moderation note の上限を検証する。
// nil（note なし）は有効で、MaxModerationNoteChars 文字を超えるときは *ValidationError を返す。
func ValidateModerationNote(note *string) error {
	if note != nil && exceedsChars(*note, MaxModerationNoteChars) {
		return NewValidationError(Msg(keyModerationNote, MaxModerationNoteChars))
	}
	return nil
}

// MaxMapURLChars は地図リンクの文字数の上限(Unicode のコードポイント数)である。
// DB の CHECK 制約 shops_map_url_max_length(000018_add_shop_map_url)と同じ値でなければならない。
const MaxMapURLChars = 2048

// ValidateMapURL は、任意の地図リンクを検証する。空(または空白だけ)は「リンクなし」として有効で (nil, nil) を
// 返す。値があるときは、MaxMapURLChars 文字以内で、scheme が http か https でなければならない(許可リストで
// あり、禁止リストではない:http・https だけを許可し、javascript:・data: など、それ以外の scheme はすべて
// 拒否する)。host も空であってはならない。有効なら、前後の空白を取り除いた値へのポインタを返す。
func ValidateMapURL(raw string) (*string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if exceedsChars(trimmed, MaxMapURLChars) {
		return nil, NewValidationError(Msg(keyMapURLTooLong, MaxMapURLChars))
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || !(strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) {
		return nil, NewValidationError(Msg(keyMapURLInvalid))
	}
	return &trimmed, nil
}

// NewShopSubmission は、ユーザーが投稿した shop を組み立てる。名前は validate
// され、status は pending で始まり（Rails ShopStatus.initial）、moderation
// note はまだなく、投稿したユーザーが creator として記録される。mapURL は任意の
// 地図リンクで、ValidateMapURL で検証される。
func NewShopSubmission(name string, creatorID string, mapURL string) (Shop, error) {
	if err := ValidateShopName(name); err != nil {
		return Shop{}, err
	}
	normalizedMapURL, err := ValidateMapURL(mapURL)
	if err != nil {
		return Shop{}, err
	}
	var loc *Coordinates
	if normalizedMapURL != nil {
		loc = ExtractCoordinatesFromMapURL(*normalizedMapURL)
	}
	return Shop{Name: name, Status: ShopStatusPending, MapURL: normalizedMapURL, Location: loc, CreatorID: &creatorID}, nil
}

// WithLocation は、指定した座標を設定した Shop のコピーを返す。
func (s Shop) WithLocation(loc *Coordinates) Shop {
	s.Location = loc
	return s
}

// WithLocationCheckedAt は、座標の確認時刻を設定した Shop のコピーを返す。
func (s Shop) WithLocationCheckedAt(t *time.Time) Shop {
	s.LocationCheckedAt = t
	return s
}

// CanBeMarkedByViewer は、viewer がこのショップに「行った／行きたい」の記録を付けられるかを返す。
// 閲覧できるショップに対してサインイン済みの利用者であれば記録できる。
func (s Shop) CanBeMarkedByViewer(viewer *User) bool {
	return viewer != nil && ShopVisibilityFor(viewer).CanView(s)
}

// Approve は active への moderation 遷移である。Rails ShopStatus と同様に、
// 現在のどの status からでも行える無条件の値遷移であり、rejected の shop の
// 再承認も許される。また、rejection を説明するためだけに存在する moderation
// note をクリアする。
func (s Shop) Approve() Shop {
	s.Status = ShopStatusActive
	s.ModerationNote = nil
	return s
}

// CanBeApproved は、承認の操作を画面が提示してよいか（状態が変わる遷移か）を返す。
// すでに active の shop の承認は、何も変えない遷移なので false である（API は、
// 冪等な同じ遷移も受け付ける）。rejected の shop の再承認は許される。
func (s Shop) CanBeApproved() bool { return s.Status != ShopStatusActive }

// CanBeRejected は、却下の操作を画面が提示してよいかを返す。すでに rejected の shop の
// 却下は、note を変えるだけの遷移として API は受け付けるが、画面は提示しない。
func (s Shop) CanBeRejected() bool { return s.Status != ShopStatusRejected }

// Reject は rejected への moderation 遷移であり、現在のどの status からでも
// 行える。省略可能な note は以前の note を置き換える（nil ならクリアされる）。
func (s Shop) Reject(note *string) Shop {
	s.Status = ShopStatusRejected
	s.ModerationNote = note
	return s
}

// CanBeClosed は、閉業の操作を行ってよいかを返す。approve/reject と違い、この遷移は
// usecase が実際に強制する（無条件の値遷移ではない）：active でまだ閉業していない shop
// だけが閉業できる。一度も active になっていない shop（pending・rejected）や、
// すでに閉業した shop は閉業できない。
func (s Shop) CanBeClosed() bool {
	return s.Status == ShopStatusActive && s.ClosedAt == nil
}

// CanBeReopened は、再開の操作を行ってよいかを返す。閉業していない shop は再開できない。
func (s Shop) CanBeReopened() bool {
	return s.ClosedAt != nil
}

// Close は shop を閉業にする（ClosedAt を t にする）。呼び出し側（usecase）は、事前に
// CanBeClosed で遷移が有効かを確かめる。
func (s Shop) Close(t time.Time) Shop {
	s.ClosedAt = &t
	return s
}

// Reopen は shop の閉業を解く（ClosedAt を nil に戻す）。呼び出し側（usecase）は、
// 事前に CanBeReopened で遷移が有効かを確かめる。
func (s Shop) Reopen() Shop {
	s.ClosedAt = nil
	return s
}

// CanBeReviewedBy は reviewable ルールの唯一の置き場であり、viewer（常に認証
// 済み。投稿にはログインが必要）がこの shop の burger の review を投稿して
// よいかどうかを決める。閉業した shop（ClosedAt が非 nil）は、status や
// viewer に関わらず、決して reviewable ではない（creator や admin であっても
// 同じ）。rejected の shop も決して reviewable ではない
// （creator や admin であっても同じで、彼らは ShopVisibility.CanView を通じて
// 閲覧はできる）。active な shop は認証済みの誰でも reviewable であり、
// pending な shop はその creator か admin のみが reviewable である。
func (s Shop) CanBeReviewedBy(viewer User) bool {
	if s.ClosedAt != nil {
		return false
	}
	switch s.Status {
	case ShopStatusActive:
		return true
	case ShopStatusPending:
		return viewer.Admin || (s.CreatorID != nil && *s.CreatorID == viewer.ID)
	default:
		return false
	}
}

// CanBeReviewedByViewer は、匿名（nil）を含む viewer が shop の burger の review を
// 投稿できるかを返す。匿名は常に false で、それ以外は CanBeReviewedBy に従う。API が
// 返す can_review の元になる値で、frontend はこの判断を再計算しない。
func (s Shop) CanBeReviewedByViewer(viewer *User) bool {
	return viewer != nil && s.CanBeReviewedBy(*viewer)
}

// ShopVisibility は viewer から導出されるフィルタ記述子である。shop が見える
// のは、ViewAll が設定されている、shop が active である、creator が ViewerID
// である、のいずれかであるとき、かつそのときに限る。この型は shop の可視性
// ルールの唯一の置き場であり、CanView がそれを in-process で適用し、
// repository は記述子を SQL パラメータへ変換するだけである。
type ShopVisibility struct {
	// ViewAll は、status に関わらずすべての shop を見えるようにする（admin）。
	ViewAll bool
	// ViewerID は、nil でない場合、このユーザーが作成した shop も status に
	// 関わらず追加で見えるようにする。
	ViewerID *string
}

// ShopVisibilityFor は viewer に対する可視性の記述子を導出する。nil は匿名
// （active な shop のみ）を意味する。
func ShopVisibilityFor(viewer *User) ShopVisibility {
	if viewer == nil {
		return ShopVisibility{}
	}
	if viewer.Admin {
		return ShopVisibility{ViewAll: true}
	}
	id := viewer.ID
	return ShopVisibility{ViewerID: &id}
}

// CanView は、この記述子の下で shop が見えるかどうかを返す。
func (v ShopVisibility) CanView(shop Shop) bool {
	if v.ViewAll || shop.Status == ShopStatusActive {
		return true
	}
	return v.ViewerID != nil && shop.CreatorID != nil && *shop.CreatorID == *v.ViewerID
}

// UserRef は、shop 詳細と review の payload に埋め込まれる {id, username} の
// projection である。
type UserRef struct {
	ID       string
	Username string
}

// ShopRef は、review の詳細に埋め込まれる {id, name} の projection である。
type ShopRef struct {
	ID   string
	Name string
}

// ShopDetail は、creator と discard されていない review を持つ shop である。
type ShopDetail struct {
	Shop
	Creator *UserRef // shop に creator がいない場合は nil
	Reviews []ShopReview
	// CanReview は、viewer がこの shop に review を投稿できるかである。viewer ごとに
	// 決まる値なので、詳細を返す usecase が CanBeReviewedByViewer で設定する。
	CanReview bool
	// CanMark は、viewer がこの shop に訪問記録・行きたいマークを付けられるかである。
	CanMark bool
	// ViewerMark は、viewer の実効ステータス(visited / want_to_go)である。未記録または匿名なら nil。
	ViewerMark *ShopMark
	// ViewerVisited は、viewer がレビュー投稿または手動マークでこのショップを訪問済みかを表す。
	ViewerVisited bool
	// Summary は、レビューの件数・評価の平均・ショップの写真である。詳細を返す usecase が設定する。
	Summary ShopSummary
}

// ShopReview は shop 詳細に表示される review 1 件であり、その author と、
// review 由来の統計を含む対象 burger を持つ。
type ShopReview struct {
	// ID は review の UUID の正規形である。
	ID        string
	Rating    int
	Comment   *string
	CreatedAt time.Time
	// VisitedAt は、実食日(日付のみ、未指定は nil)である。Review.VisitedAt と同じ意味を持つ。
	VisitedAt *time.Time
	// PhotoKey は保存先のキー、PhotoURL は usecase が設定する公開 URL。写真がなければ nil。
	PhotoKey *string
	PhotoURL *string
	User     *UserRef
	Burger   *ShopReviewBurger
}

// ShopReviewBurger は統計付きの対象 burger であり、統計はまだ計算されて
// いない場合はゼロである。
type ShopReviewBurger struct {
	// ID は burger の UUID の正規形である。
	ID            string
	Name          string
	AverageRating float64
	ReviewCount   int64
	WeightedScore float64
	Confidence    float64
}

// ---- repository の契約(実装は adapter/repository) ----

// ShopRepository は shop の書き込みの契約である。domain が宣言し、呼び出すのは
// domain のコード（書き込みオブジェクトの Shops）だけで、usecase は呼ばない
// （読み取りは usecase の ShopQuery）。実装は smallint の status のエンコードを自分の内部に留め、
// id に一致する shop がないときは（wrap された）ErrShopNotFound を返す。
// 書き込み専用で、読み取りのメソッドは置かない。
type ShopRepository interface {
	// CreateShop は新しい shop を永続化し、生成された id つきで返す。
	CreateShop(ctx context.Context, shop Shop) (Shop, error)
	// UpdateShopName は、id の shop の name と map_url だけを永続化し、保存された行を
	// 返す。カラム限定なので、並行する status の変更が古いスナップショットで
	// 元に戻されることは決してない。
	UpdateShopName(ctx context.Context, id string, name string, mapURL *string) (Shop, error)
	// UpdateShopStatus は、id の shop の status と moderation note だけを
	// 永続化し、保存された行を返す。カラム限定なので、並行する rename が
	// 古いスナップショットで元に戻されることは決してない。
	UpdateShopStatus(ctx context.Context, id string, status ShopStatus, note *string) (Shop, error)
	// UpdateShopClosedAt は、id の shop の closed_at だけを永続化し、保存された行を
	// 返す。カラム限定なので、並行する name/status の変更が古いスナップショットで
	// 元に戻されることは決してない。
	UpdateShopClosedAt(ctx context.Context, id string, closedAt *time.Time) (Shop, error)
	// UpdateShopDetails は、id の shop の name・map_url・座標・座標確認時刻を 1 文で更新し、保存された行を返す。
	UpdateShopDetails(ctx context.Context, id string, name string, mapURL *string, location *Coordinates, checkedAt *time.Time) (Shop, error)
	// UpdateShopLocation は、まだ座標も確認時刻も入っておらず map_url が expectedMapURL のままの行に限り、座標と確認時刻を保存する。
	UpdateShopLocation(ctx context.Context, id string, expectedMapURL *string, location *Coordinates, checkedAt time.Time) error
}

// ---- 書き込みオブジェクト(repository を呼ぶのは domain のコードだけ) ----

// Shops は shop 集約の書き込みオブジェクトである。ShopRepository を持つのは
// この型だけで、usecase は repository に依存せず、shop の書き込みをここに任せる。
// shop だけを更新する書き込みは、Service ではなくこの型に置く（Service は複数の
// 集約を跨ぐ更新だけに使う。domain/doc.go を参照）。現時点では repository の
// 書き込みを 1 対 1 で包んでいる。shop に関する domain の手順が増えたときは、
// usecase ではここへ置く。
type Shops struct {
	repo ShopRepository
}

// NewShops は repo を使う Shops を返す。
func NewShops(repo ShopRepository) *Shops {
	return &Shops{repo: repo}
}

// Create は新しい shop を永続化し、生成された id つきで返す。
func (s *Shops) Create(ctx context.Context, shop Shop) (Shop, error) {
	return s.repo.CreateShop(ctx, shop)
}

// UpdateName は、id の shop の name と map_url だけを永続化し、保存された行を返す。
func (s *Shops) UpdateName(ctx context.Context, id string, name string, mapURL *string) (Shop, error) {
	return s.repo.UpdateShopName(ctx, id, name, mapURL)
}

// UpdateStatus は、id の shop の status と moderation note だけを永続化し、
// 保存された行を返す。
func (s *Shops) UpdateStatus(ctx context.Context, id string, status ShopStatus, note *string) (Shop, error) {
	return s.repo.UpdateShopStatus(ctx, id, status, note)
}

// UpdateClosedAt は、id の shop の closed_at だけを永続化し、保存された行を返す。
func (s *Shops) UpdateClosedAt(ctx context.Context, id string, closedAt *time.Time) (Shop, error) {
	return s.repo.UpdateShopClosedAt(ctx, id, closedAt)
}

// UpdateDetails は、id の shop の名前・地図リンク・座標・確認時刻を更新し、保存された行を返す。
func (s *Shops) UpdateDetails(ctx context.Context, id string, name string, mapURL *string, location *Coordinates, checkedAt *time.Time) (Shop, error) {
	return s.repo.UpdateShopDetails(ctx, id, name, mapURL, location, checkedAt)
}

// UpdateLocation は、対象とした地図リンクや座標が並行編集されていないときに限り、座標と確認時刻を更新する。
func (s *Shops) UpdateLocation(ctx context.Context, id string, expectedMapURL *string, location *Coordinates, checkedAt time.Time) error {
	return s.repo.UpdateShopLocation(ctx, id, expectedMapURL, location, checkedAt)
}
