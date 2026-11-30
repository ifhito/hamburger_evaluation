package query_test

import (
	"context"
	"testing"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/query"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/testutil/dbtest"
)

func TestShopMapAndUserMapQueries(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping DB-backed query test in short mode")
	}
	ctx := context.Background()
	conn, _ := dbtest.New(t)
	shopQuery := query.NewShopQuery(conn)
	markQuery := query.NewShopMarkQuery(conn)

	insertUser := `INSERT INTO users (email, username, password_digest, admin) VALUES ($1, $2, 'x', $3) RETURNING id`
	alice := dbtest.InsertUserRow(ctx, t, conn, insertUser, "alice@example.com", "alice", false)

	var shibuyaID, osakaID, unpinnedID string
	if err := conn.QueryRow(ctx,
		`INSERT INTO shops (name, status, latitude, longitude, location_checked_at) VALUES ('渋谷バーガー', 1, 35.658034, 139.701636, now()) RETURNING id`,
	).Scan(&shibuyaID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx,
		`INSERT INTO shops (name, status, latitude, longitude, location_checked_at) VALUES ('大阪ダイナー', 1, 34.702485, 135.495951, now()) RETURNING id`,
	).Scan(&osakaID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx,
		`INSERT INTO shops (name, status, map_url) VALUES ('座標未解決ショップ', 1, 'https://maps.app.goo.gl/pending') RETURNING id`,
	).Scan(&unpinnedID); err != nil {
		t.Fatal(err)
	}

	// 渋谷バーガーにレビュー1件、大阪ダイナーに手動の「行きたい(2)」を登録する
	var burgerID string
	if err := conn.QueryRow(ctx, `INSERT INTO burgers (name) VALUES ('クラシック') RETURNING id`).Scan(&burgerID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO shops_burgers (shop_id, burger_id) VALUES ($1, $2)`, shibuyaID, burgerID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO reviews (user_id, burger_id, rating, comment) VALUES ($1, $2, 5, '最高')`, alice, burgerID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO user_shop_marks (user_id, shop_id, mark) VALUES ($1, $2, 2)`, alice, osakaID); err != nil {
		t.Fatal(err)
	}

	t.Run("表示範囲指定で地図上のショップを絞り込み、管理者を含む閲覧者の訪問状態も一緒に返す", func(t *testing.T) {
		tokyoBox := &domain.BoundingBox{South: 35.5, West: 139.5, North: 35.8, East: 139.9}
		vis := domain.ShopVisibility{ViewerID: &alice}
		got, err := shopQuery.ListMapShops(ctx, vis, &alice, "", tokyoBox, 100)
		if err != nil {
			t.Fatalf("ListMapShops err = %v", err)
		}
		if len(got) != 1 || got[0].ID != shibuyaID || !got[0].ViewerVisited {
			t.Fatalf("got = %+v, want Shibuya visited", got)
		}

		// 管理者(ViewAll: true, ViewerID: nil)でも markUserID を渡せば本人の訪問状態が返る。
		adminVis := domain.ShopVisibility{ViewAll: true, ViewerID: nil}
		adminGot, err := shopQuery.ListMapShops(ctx, adminVis, &alice, "", tokyoBox, 100)
		if err != nil {
			t.Fatalf("ListMapShops(admin) err = %v", err)
		}
		if len(adminGot) != 1 || !adminGot[0].ViewerVisited {
			t.Fatalf("adminGot = %+v, want ViewerVisited true for admin", adminGot)
		}
	})

	t.Run("未解決ショップ一覧とマイマップ用エントリを正しく取得できる", func(t *testing.T) {
		unresolved, err := shopQuery.ListUnresolvedShopLocations(ctx, 10)
		if err != nil {
			t.Fatalf("ListUnresolvedShopLocations err = %v", err)
		}
		if len(unresolved) != 1 || unresolved[0].ID != unpinnedID {
			t.Fatalf("unresolved = %+v, want %s", unresolved, unpinnedID)
		}

		reviewCnt, manualMark, err := markQuery.GetViewerShopVisitState(ctx, alice, shibuyaID)
		if err != nil {
			t.Fatalf("GetViewerShopVisitState(unmarked) err = %v", err)
		}
		if reviewCnt != 1 || manualMark != nil {
			t.Errorf("shibuya state = (%d, %v), want (1, nil)", reviewCnt, manualMark)
		}

		entries, err := markQuery.ListUserMapEntries(ctx, alice, true, domain.ShopVisibility{ViewerID: &alice})
		if err != nil {
			t.Fatalf("ListUserMapEntries err = %v", err)
		}
		if len(entries) != 2 {
			t.Fatalf("entries = %+v, want 2 entries", entries)
		}

		publicEntries, err := markQuery.ListUserMapEntries(ctx, alice, false, domain.ShopVisibility{})
		if err != nil {
			t.Fatalf("ListUserMapEntries(public) err = %v", err)
		}
		if len(publicEntries) != 1 || publicEntries[0].Shop.ID != shibuyaID {
			t.Fatalf("publicEntries = %+v, want only visited Shibuya", publicEntries)
		}
	})
}
