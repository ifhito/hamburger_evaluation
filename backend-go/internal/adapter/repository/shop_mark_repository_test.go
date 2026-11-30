package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/adapter/repository"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/testutil/dbtest"
)

func TestShopCoordinatesAndMarkRepository(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping DB-backed repository test in short mode")
	}
	ctx := context.Background()
	conn, _ := dbtest.New(t)
	shopRepo := repository.NewShopRepository(conn)
	markRepo := repository.NewShopMarkRepository(conn)

	insertUser := `INSERT INTO users (email, username, password_digest, admin) VALUES ($1, $2, 'x', $3) RETURNING id`
	alice := dbtest.InsertUserRow(ctx, t, conn, insertUser, "alice@example.com", "alice", false)

	t.Run("座標つきショップの作成・競合安全な座標更新・手動マークの保存と削除がDBに永続化される", func(t *testing.T) {
		loc := &domain.Coordinates{Latitude: 35.658034, Longitude: 139.701636}
		created, err := shopRepo.CreateShop(ctx, domain.Shop{
			Name:      "Pinned Shack",
			Status:    domain.ShopStatusActive,
			Location:  loc,
			CreatorID: &alice,
		})
		if err != nil {
			t.Fatalf("CreateShop err = %v", err)
		}
		if created.Location == nil || created.Location.Latitude != 35.658034 {
			t.Fatalf("created.Location = %+v", created.Location)
		}

		// すでに座標が入っている行に対してワーカー用 UpdateShopLocation を呼んでも、既存の座標を上書きしない。
		ignoredLoc := &domain.Coordinates{Latitude: 34.702485, Longitude: 135.495951}
		if err := shopRepo.UpdateShopLocation(ctx, created.ID, nil, ignoredLoc, time.Now().UTC()); err != nil {
			t.Fatalf("UpdateShopLocation(already set) err = %v", err)
		}
		var savedLat float64
		if err := conn.QueryRow(ctx, `SELECT latitude FROM shops WHERE id = $1`, created.ID).Scan(&savedLat); err != nil {
			t.Fatal(err)
		}
		if savedLat != 35.658034 {
			t.Errorf("savedLat = %v, want unchanged 35.658034", savedLat)
		}

		// 未解決ショップで map_url が一致する行には座標と確認時刻が保存される。
		mapURL := "https://maps.app.goo.gl/unresolved"
		unpinned, err := shopRepo.CreateShop(ctx, domain.Shop{
			Name:      "Unpinned Shack",
			Status:    domain.ShopStatusActive,
			MapURL:    &mapURL,
			CreatorID: &alice,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := shopRepo.UpdateShopLocation(ctx, unpinned.ID, &mapURL, ignoredLoc, time.Now().UTC()); err != nil {
			t.Fatalf("UpdateShopLocation(unresolved) err = %v", err)
		}
		if err := conn.QueryRow(ctx, `SELECT latitude FROM shops WHERE id = $1`, unpinned.ID).Scan(&savedLat); err != nil {
			t.Fatal(err)
		}
		if savedLat != 34.702485 {
			t.Errorf("savedLat = %v, want 34.702485", savedLat)
		}

		if err := markRepo.UpdateShopMark(ctx, alice, created.ID, domain.ShopMarkWantToGo); err != nil {
			t.Fatalf("UpdateShopMark want_to_go err = %v", err)
		}
		if err := markRepo.UpdateShopMark(ctx, alice, created.ID, domain.ShopMarkVisited); err != nil {
			t.Fatalf("UpdateShopMark visited err = %v", err)
		}

		var savedMark int16
		if err := conn.QueryRow(ctx,
			`SELECT mark FROM user_shop_marks WHERE user_id = $1 AND shop_id = $2`,
			alice, created.ID,
		).Scan(&savedMark); err != nil {
			t.Fatalf("select mark: %v", err)
		}
		if savedMark != 1 {
			t.Errorf("savedMark = %d, want 1 (visited)", savedMark)
		}

		if err := markRepo.DiscardShopMark(ctx, alice, created.ID); err != nil {
			t.Fatalf("DiscardShopMark err = %v", err)
		}
		var count int
		if err := conn.QueryRow(ctx,
			`SELECT COUNT(*) FROM user_shop_marks WHERE user_id = $1 AND shop_id = $2`,
			alice, created.ID,
		).Scan(&count); err != nil {
			t.Fatalf("count mark: %v", err)
		}
		if count != 0 {
			t.Errorf("count = %d, want 0 after discard", count)
		}
	})
}
