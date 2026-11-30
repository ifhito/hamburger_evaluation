package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ifhito/hamburger_evaluation/backend-go/internal/domain"
)

// DefaultShopLocationBatch は 1 サイクルあたりに座標解決を試みる既存ショップ数の上限である。
const DefaultShopLocationBatch int32 = 3

const maxLocationResolveAttempts = 3
const maxTrackedFailures = 512

// ShopLocationWorker は、地図リンク(map_url)を持ちながらまだ座標が解決されていないショップを
// バックグラウンドで少しずつ解決して保存するワーカーである。
type ShopLocationWorker struct {
	mapQuery ShopMapQuery
	shops    *domain.Shops
	resolver MapURLResolver
	clock    Clock
	batch    int32

	mu       sync.Mutex
	failures map[string]int
}

// NewShopLocationWorker は ShopLocationWorker を返す。
func NewShopLocationWorker(mapQuery ShopMapQuery, shops *domain.Shops, resolver MapURLResolver, clock Clock, batch int32) *ShopLocationWorker {
	if batch <= 0 {
		batch = DefaultShopLocationBatch
	}
	return &ShopLocationWorker{
		mapQuery: mapQuery,
		shops:    shops,
		resolver: resolver,
		clock:    clock,
		batch:    batch,
		failures: make(map[string]int),
	}
}

func (w *ShopLocationWorker) recordTransientFailure(shopID string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.failures) >= maxTrackedFailures {
		for k := range w.failures {
			delete(w.failures, k)
			break
		}
	}
	w.failures[shopID]++
	return w.failures[shopID]
}

func (w *ShopLocationWorker) clearFailure(shopID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.failures, shopID)
}

// RunOnce は未解決ショップを上限 batch 件まで取り出し、URL から座標を解決して保存する。
func (w *ShopLocationWorker) RunOnce(ctx context.Context) (int, error) {
	if w.mapQuery == nil || w.shops == nil {
		return 0, nil
	}
	unresolved, err := w.mapQuery.ListUnresolvedShopLocations(ctx, w.batch)
	if err != nil {
		return 0, fmt.Errorf("shop location worker: %w", err)
	}
	done := 0
	for _, shop := range unresolved {
		if err := ctx.Err(); err != nil {
			return done, err
		}
		var loc *domain.Coordinates
		if shop.MapURL != nil {
			loc = domain.ExtractCoordinatesFromMapURL(*shop.MapURL)
			if loc == nil && w.resolver != nil {
				resolveCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
				resolved, resolveErr := w.resolver.ResolveMapURL(resolveCtx, *shop.MapURL)
				cancel()
				if ctx.Err() != nil {
					return done, ctx.Err()
				}
				if resolveErr != nil {
					attempts := w.recordTransientFailure(shop.ID)
					slog.Warn("shop map url resolution failed",
						"shop_id", shop.ID, "attempts", attempts, "error", resolveErr)
					if attempts < maxLocationResolveAttempts {
						// 一時的な通信エラーは次のサイクルで再試行する。
						continue
					}
				} else {
					loc = resolved
				}
			}
		}
		if err := w.shops.UpdateLocation(ctx, shop.ID, shop.MapURL, loc, w.clock.Now()); err != nil {
			if ctx.Err() != nil {
				return done, ctx.Err()
			}
			slog.Error("shop location update failed", "shop_id", shop.ID, "error", err)
			continue
		}
		w.clearFailure(shop.ID)
		done++
	}
	return done, nil
}
