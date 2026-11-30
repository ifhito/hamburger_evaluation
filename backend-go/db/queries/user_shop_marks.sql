-- name: UpsertUserShopMark :exec
-- 利用者のショップ記録(1=行った、2=行きたい)を保存または上書きする。
INSERT INTO user_shop_marks (user_id, shop_id, mark)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, shop_id) DO UPDATE
SET mark = EXCLUDED.mark,
    updated_at = now();

-- name: DeleteUserShopMark :exec
-- 利用者のショップ手動記録を消去する。
DELETE FROM user_shop_marks
WHERE user_id = $1 AND shop_id = $2;

-- name: GetViewerShopVisitState :one
-- 指定ショップに対する閲覧者の有効なレビュー件数と手動マーク(未記録は 0)を取得する。
SELECT
    (
        SELECT COUNT(*)::bigint
        FROM reviews r
        JOIN shops_burgers sb ON sb.burger_id = r.burger_id
        JOIN users u ON u.id = r.user_id
        WHERE sb.shop_id = sqlc.arg(shop_id)::uuid
          AND r.user_id = sqlc.arg(user_id)::uuid
          AND r.discarded_at IS NULL
          AND u.discarded_at IS NULL
    ) AS review_count,
    COALESCE((
        SELECT usm.mark
        FROM user_shop_marks usm
        WHERE usm.shop_id = sqlc.arg(shop_id)::uuid
          AND usm.user_id = sqlc.arg(user_id)::uuid
    ), 0)::smallint AS manual_mark;

-- name: ListUserMapEntries :many
-- プロフィール画面のマイマップ用：対象ユーザーがレビュー投稿またはマークした可視のショップを返す。
-- 評価平均の丸めは domain.RoundAverageRating が担うため、SQL は合計点と件数だけを返す。
-- 他人・匿名の閲覧時は include_want_to_go = false により「行きたい」のみの行を LIMIT 前に除外する。
WITH user_shop_reviews AS (
    SELECT
        sb.shop_id,
        COUNT(*)::bigint AS user_review_count,
        COALESCE(SUM(r.rating), 0)::bigint AS user_rating_sum,
        MAX(COALESCE((r.visited_at::timestamp AT TIME ZONE 'UTC'), r.created_at))::timestamptz AS last_visited_at
    FROM reviews r
    JOIN shops_burgers sb ON sb.burger_id = r.burger_id
    JOIN users u ON u.id = r.user_id
    WHERE r.user_id = sqlc.arg(target_user_id)::uuid
      AND r.discarded_at IS NULL
      AND u.discarded_at IS NULL
    GROUP BY sb.shop_id
),
user_latest_reviews AS (
    SELECT DISTINCT ON (sb.shop_id)
        sb.shop_id,
        r.id AS latest_review_id
    FROM reviews r
    JOIN shops_burgers sb ON sb.burger_id = r.burger_id
    JOIN users u ON u.id = r.user_id
    WHERE r.user_id = sqlc.arg(target_user_id)::uuid
      AND r.discarded_at IS NULL
      AND u.discarded_at IS NULL
    ORDER BY sb.shop_id, r.created_at DESC, r.id DESC
)
SELECT
    s.id, s.name, s.status, s.moderation_note, s.map_url, s.latitude, s.longitude, s.creator_id, s.closed_at,
    COALESCE(ss.review_count, 0)::bigint AS review_count,
    ss.average_rating,
    ss.photo_key,
    usm.mark AS manual_mark,
    usm.updated_at AS marked_at,
    COALESCE(usr.user_review_count, 0)::bigint AS user_review_count,
    COALESCE(usr.user_rating_sum, 0)::bigint AS user_rating_sum,
    usr.last_visited_at,
    ulr.latest_review_id
FROM shops s
LEFT JOIN shop_stats ss ON ss.shop_id = s.id
LEFT JOIN user_shop_marks usm ON usm.shop_id = s.id AND usm.user_id = sqlc.arg(target_user_id)::uuid
LEFT JOIN user_shop_reviews usr ON usr.shop_id = s.id
LEFT JOIN user_latest_reviews ulr ON ulr.shop_id = s.id
WHERE (usr.user_review_count > 0
       OR usm.mark = 1
       OR (sqlc.arg(include_want_to_go)::boolean AND usm.mark = 2))
  AND (sqlc.arg(view_all)::boolean
       OR s.status = 1
       OR s.creator_id = sqlc.narg(viewer_id)::uuid)
ORDER BY COALESCE(usr.last_visited_at, usm.updated_at) DESC NULLS LAST, s.name, s.id
LIMIT 500;
