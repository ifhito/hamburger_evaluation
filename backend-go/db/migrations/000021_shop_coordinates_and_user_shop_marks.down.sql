DROP TABLE IF EXISTS user_shop_marks;
DROP INDEX IF EXISTS idx_shops_unresolved_locations;
DROP INDEX IF EXISTS idx_shops_coordinates;
ALTER TABLE shops
    DROP CONSTRAINT IF EXISTS shops_longitude_range_check,
    DROP CONSTRAINT IF EXISTS shops_latitude_range_check,
    DROP CONSTRAINT IF EXISTS shops_coordinates_pair_check,
    DROP COLUMN IF EXISTS location_checked_at,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS latitude;
