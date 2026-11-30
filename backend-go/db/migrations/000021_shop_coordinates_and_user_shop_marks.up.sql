-- ショップの緯度・経度と、地図リンクからの座標自動解決の記録時刻を追加する。
-- 緯度と経度は必ず組で持ち(片方だけの保存は禁止)、有効範囲(-90〜90、-180〜180)を制約で保証する。
ALTER TABLE shops
    ADD COLUMN IF NOT EXISTS latitude double precision,
    ADD COLUMN IF NOT EXISTS longitude double precision,
    ADD COLUMN IF NOT EXISTS location_checked_at timestamptz;

ALTER TABLE shops
    DROP CONSTRAINT IF EXISTS shops_coordinates_pair_check,
    DROP CONSTRAINT IF EXISTS shops_latitude_range_check,
    DROP CONSTRAINT IF EXISTS shops_longitude_range_check;

ALTER TABLE shops
    ADD CONSTRAINT shops_coordinates_pair_check CHECK ((latitude IS NULL) = (longitude IS NULL)),
    ADD CONSTRAINT shops_latitude_range_check CHECK (latitude BETWEEN -90 AND 90),
    ADD CONSTRAINT shops_longitude_range_check CHECK (longitude BETWEEN -180 AND 180);

-- 地図の表示範囲(南・西・北・東)でピンを絞り込むための部分インデックス。
CREATE INDEX IF NOT EXISTS idx_shops_coordinates ON shops (latitude, longitude)
    WHERE latitude IS NOT NULL AND longitude IS NOT NULL;

-- バックグラウンドの座標解決ワーカーが未解決ショップを走査するための部分インデックス。
CREATE INDEX IF NOT EXISTS idx_shops_unresolved_locations ON shops (created_at DESC, id DESC)
    WHERE latitude IS NULL AND map_url IS NOT NULL AND location_checked_at IS NULL;

-- 利用者ごとのショップ訪問記録・ブックマーク(1 = 行った、2 = 行きたい)。
-- レビュー投稿による自動的な「行った」判定とは独立に、手動の記録を保持する。
CREATE TABLE IF NOT EXISTS user_shop_marks (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    shop_id uuid NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    mark smallint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, shop_id),
    CONSTRAINT user_shop_marks_mark_check CHECK (mark IN (1, 2))
);

CREATE INDEX IF NOT EXISTS idx_user_shop_marks_shop_id ON user_shop_marks (shop_id);
