package domain_test

import (
	"errors"
	"testing"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
	"github.com/ifhito/hamburger_evaluation/backend-go/internal/testutil/uid"
)

func TestShopMarkRules(t *testing.T) {
	t.Run("visited と want_to_go だけを正しい記録種別として受け付ける", func(t *testing.T) {
		for _, raw := range []string{"visited", " want_to_go "} {
			if _, err := domain.ParseShopMark(raw); err != nil {
				t.Fatalf("ParseShopMark(%q) err = %v", raw, err)
			}
		}
		_, err := domain.ParseShopMark("favorite")
		var vErr *domain.ValidationError
		if !errors.As(err, &vErr) {
			t.Fatalf("err = %v, want *domain.ValidationError", err)
		}
	})

	t.Run("レビュー投稿があるショップは手動マークが want_to_go でも実効ステータスが visited になる", func(t *testing.T) {
		want := domain.ShopMarkWantToGo
		got := domain.EffectiveVisitStatus(2, &want)
		if got == nil || *got != domain.ShopMarkVisited {
			t.Fatalf("got = %v, want visited", got)
		}
	})

	t.Run("マイマップは他人の閲覧時に行きたいメモを隠し、本人の閲覧時には両方を含める", func(t *testing.T) {
		alice := domain.User{ID: uid.N(1), Username: "alice"}
		bob := domain.User{ID: uid.N(2), Username: "bob"}
		visited := domain.ShopMarkVisited
		want := domain.ShopMarkWantToGo
		loc := &domain.Coordinates{Latitude: 35.68, Longitude: 139.76}

		entries := []domain.UserMapRawEntry{
			{
				Shop:            domain.Shop{ID: uid.N(10), Name: "Reviewed Burger", Status: domain.ShopStatusActive, Location: loc},
				UserReviewCount: 1,
			},
			{
				Shop:       domain.Shop{ID: uid.N(11), Name: "Manual Visited", Status: domain.ShopStatusActive},
				ManualMark: &visited,
			},
			{
				Shop:       domain.Shop{ID: uid.N(12), Name: "Secret Want", Status: domain.ShopStatusActive, Location: loc},
				ManualMark: &want,
			},
		}

		publicView := domain.BuildUserMap(&bob, alice.ID, entries)
		if publicView.CanManageMarks {
			t.Error("他人の閲覧で CanManageMarks が true になった")
		}
		if publicView.WantToGoCount != nil {
			t.Errorf("他人の閲覧で WantToGoCount = %v, want nil", publicView.WantToGoCount)
		}
		if publicView.VisitedCount != 2 || len(publicView.Items) != 2 || publicView.PinnedCount != 1 {
			t.Errorf("publicView = %+v, want 2 visited items and 1 pinned", publicView)
		}

		ownerView := domain.BuildUserMap(&alice, alice.ID, entries)
		if !ownerView.CanManageMarks {
			t.Error("本人の閲覧で CanManageMarks が false になった")
		}
		if ownerView.WantToGoCount == nil || *ownerView.WantToGoCount != 1 {
			t.Errorf("本人の閲覧で WantToGoCount = %v, want 1", ownerView.WantToGoCount)
		}
		if ownerView.VisitedCount != 2 || len(ownerView.Items) != 3 || ownerView.PinnedCount != 2 {
			t.Errorf("ownerView = %+v, want 3 items and 2 pinned", ownerView)
		}
	})
}
