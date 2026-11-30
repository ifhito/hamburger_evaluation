import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useAuth } from "../../auth/AuthProvider";
import { useRatingRange } from "../../reviews/hooks/useRatingRange";
import { ApiError } from "../../../api/client/buildApiClient";
import { ShopMapCanvas, type ShopMapPin } from "../../../components/ShopMapCanvas";
import { Layout } from "../../../components/Layout";
import { Alert } from "../../../components/ui/Alert";
import { Badge } from "../../../components/ui/Badge";
import { Button } from "../../../components/ui/Button";
import { LinkButton } from "../../../components/ui/LinkButton";
import { Photo } from "../../../components/ui/Photo";
import { RatingBurger } from "../../../components/ui/RatingBurger";
import { TextLink } from "../../../components/ui/TextLink";
import { Loading } from "../../../components/ui/states";
import { ShopMarkButtons } from "../components/ShopMarkButtons";
import { searchLocationCandidates, useMapShops } from "../hooks/useShopMap";
import type { LocationCandidate, MapBounds, MapShop } from "../api/types";
import styles from "./shopMapPage.module.css";

type VisitFilter = "all" | "visited" | "want_to_go" | "unvisited";

function boundsAround(lat: number, lng: number, delta = 0.035): MapBounds {
  return {
    south: Math.max(-89.9, lat - delta),
    west: Math.max(-179.9, lng - delta),
    north: Math.min(89.9, lat + delta),
    east: Math.min(179.9, lng + delta),
  };
}

export default function ShopMapPage() {
  const { t } = useTranslation();
  return (
    <Layout>
      <div className={styles.backRow}>
        <TextLink to="/shops">{t("shops.map.backToList")}</TextLink>
      </div>
      <ShopMapContent />
    </Layout>
  );
}

// 地図から店舗を検索し、訪問ステータスで絞り込み・ワンタップ記録できる画面本体。
export function ShopMapContent({ hideHeading = false }: { hideHeading?: boolean }) {
  const { t } = useTranslation();
  const { user, isLoading: authLoading } = useAuth();
  const ratingRange = useRatingRange();

  const [keyword, setKeyword] = useState("");
  const [visitFilter, setVisitFilter] = useState<VisitFilter>("all");
  const [appliedBounds, setAppliedBounds] = useState<MapBounds | null>(null);
  const [pendingBounds, setPendingBounds] = useState<MapBounds | null>(null);
  const [mapCenter, setMapCenter] = useState<[number, number] | undefined>(undefined);
  const [mapZoom, setMapZoom] = useState<number>(12);
  const [selectedShopId, setSelectedShopId] = useState<string | null>(null);

  const [areaQuery, setAreaQuery] = useState("");
  const [areaCandidates, setAreaCandidates] = useState<LocationCandidate[]>([]);
  const [isSearchingArea, setIsSearchingArea] = useState(false);
  const [isLocating, setIsLocating] = useState(false);
  const [areaError, setAreaError] = useState<string | null>(null);

  const {
    data: rawShops,
    isLoading,
    error,
  } = useMapShops({ keyword: keyword.trim() || undefined, bounds: appliedBounds }, user?.id ?? null, {
    enabled: !authLoading,
  });

  const shops = (rawShops ?? []).filter((shop) => {
    if (visitFilter === "visited") return shop.viewerVisited || shop.viewerMark === "visited";
    if (visitFilter === "want_to_go") return shop.viewerMark === "want_to_go";
    if (visitFilter === "unvisited") return !shop.viewerVisited && shop.viewerMark !== "visited";
    return true;
  });

  const pins: ShopMapPin[] = shops.map((shop) => ({
    id: shop.id,
    name: shop.name,
    latitude: shop.latitude,
    longitude: shop.longitude,
    tone:
      shop.viewerVisited || shop.viewerMark === "visited"
        ? "visited"
        : shop.viewerMark === "want_to_go"
          ? "want_to_go"
          : "default",
  }));

  const selectedShop: MapShop | null =
    shops.find((s) => s.id === selectedShopId) ?? (shops.length > 0 ? shops[0] : null);

  const handleAreaSearch = async (e: FormEvent) => {
    e.preventDefault();
    const q = areaQuery.trim();
    if (!q || isSearchingArea) return;
    setIsSearchingArea(true);
    setAreaError(null);
    try {
      const found = await searchLocationCandidates(q);
      setAreaCandidates(found);
      if (found.length === 0) {
        setAreaError(t("shops.map.areaNotFound"));
        return;
      }
      jumpToCandidate(found[0]);
    } catch (err) {
      setAreaError(err instanceof ApiError ? err.messages.join(" / ") : t("shops.map.areaError"));
    } finally {
      setIsSearchingArea(false);
    }
  };

  const jumpToCandidate = (cand: LocationCandidate) => {
    setAreaError(null);
    setMapCenter([cand.latitude, cand.longitude]);
    setMapZoom(14);
    const nextBounds = boundsAround(cand.latitude, cand.longitude, 0.04);
    setAppliedBounds(nextBounds);
    setPendingBounds(null);
  };

  const handleCurrentLocation = () => {
    if (!("geolocation" in navigator)) {
      setAreaError(t("shops.map.geolocationUnsupported"));
      return;
    }
    setIsLocating(true);
    setAreaError(null);
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setIsLocating(false);
        const lat = Number(pos.coords.latitude.toFixed(6));
        const lng = Number(pos.coords.longitude.toFixed(6));
        setMapCenter([lat, lng]);
        setMapZoom(14);
        setAppliedBounds(boundsAround(lat, lng, 0.035));
        setPendingBounds(null);
      },
      () => {
        setIsLocating(false);
        setAreaError(t("shops.map.geolocationDenied"));
      },
      { enableHighAccuracy: false, timeout: 8000 },
    );
  };

  return (
    <div className={styles.page}>
      {!hideHeading && (
        <header className={styles.header}>
          <div className={styles.titleRow}>
            <h1 className={styles.title}>{t("shops.map.title")}</h1>
            {user && (
              <LinkButton variant="primary" to="/shops/new">
                {t("shops.list.addShop")}
              </LinkButton>
            )}
          </div>
          <p className={styles.lead}>{t("shops.map.lead")}</p>
        </header>
      )}

      <div className={styles.searchPanel}>
        <form className={styles.areaForm} onSubmit={(e) => void handleAreaSearch(e)} noValidate>
          <input
            type="text"
            aria-label={t("shops.map.areaPlaceholder")}
            className={styles.input}
            value={areaQuery}
            onChange={(e) => setAreaQuery(e.target.value)}
            placeholder={t("shops.map.areaPlaceholder")}
          />
          <Button type="submit" variant="secondary" isLoading={isSearchingArea}>
            {t("shops.map.areaSearchButton")}
          </Button>
          <Button
            type="button"
            variant="secondary"
            isLoading={isLocating}
            onClick={handleCurrentLocation}
          >
            {isLocating ? t("shops.map.locating") : t("shops.map.currentLocation")}
          </Button>
          {appliedBounds && (
            <Button
              type="button"
              variant="secondary"
              onClick={() => {
                setAppliedBounds(null);
                setPendingBounds(null);
              }}
            >
              {t("shops.map.showAllAreas")}
            </Button>
          )}
        </form>

        {areaCandidates.length > 1 && (
          <div className={styles.candidateRow}>
            {areaCandidates.map((cand, i) => (
              <button
                key={`${cand.latitude}-${cand.longitude}-${i}`}
                type="button"
                className={styles.candidateChip}
                onClick={() => jumpToCandidate(cand)}
              >
                {cand.displayName}
              </button>
            ))}
          </div>
        )}

        <div className={styles.filterRow}>
          <input
            type="text"
            aria-label={t("shops.map.keywordPlaceholder")}
            className={styles.keywordInput}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder={t("shops.map.keywordPlaceholder")}
          />
          {user && (
            <div className={styles.filterPills} role="group">
              {(["all", "visited", "want_to_go", "unvisited"] as const).map((key) => {
                const labelKey =
                  key === "all"
                    ? "shops.map.filterAll"
                    : key === "visited"
                      ? "shops.map.filterVisited"
                      : key === "want_to_go"
                        ? "shops.map.filterWantToGo"
                        : "shops.map.filterUnvisited";
                return (
                  <button
                    key={key}
                    type="button"
                    aria-pressed={visitFilter === key}
                    className={visitFilter === key ? `${styles.pill} ${styles.pillActive}` : styles.pill}
                    onClick={() => setVisitFilter(key)}
                  >
                    {t(labelKey)}
                  </button>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {areaError && <Alert message={areaError} />}
      {error && <Alert message={t("shops.list.loadError")} />}

      <div className={styles.mapStage}>
        <ShopMapCanvas
          pins={pins}
          selectedPinId={selectedShop?.id ?? null}
          center={mapCenter}
          zoom={mapZoom}
          fitToPinsKey={!appliedBounds && !mapCenter && pins.length > 0 ? "initial" : undefined}
          ariaLabel={t("shops.map.mapAriaLabel")}
          selectPinAria={(name) => t("shops.map.selectShopAria", { name })}
          onSelectPin={(id) => setSelectedShopId(id)}
          onViewportChange={(b) => setPendingBounds(b)}
        />
        {pendingBounds && (
          <div className={styles.floatingAction}>
            <Button
              type="button"
              variant="primary"
              onClick={() => {
                setAppliedBounds(pendingBounds);
                setPendingBounds(null);
              }}
            >
              {t("shops.map.searchThisArea")}
            </Button>
          </div>
        )}
      </div>

      <div className={styles.metaBar}>
        <span className={styles.resultCount}>{t("shops.map.resultCount", { count: shops.length })}</span>
        <div className={styles.legend}>
          <span className={styles.legendItem}>
            <i className={`${styles.dot} ${styles.dotVisited}`} aria-hidden="true" />
            {t("shops.map.legendVisited")}
          </span>
          <span className={styles.legendItem}>
            <i className={`${styles.dot} ${styles.dotWant}`} aria-hidden="true" />
            {t("shops.map.legendWantToGo")}
          </span>
          <span className={styles.legendItem}>
            <i className={`${styles.dot} ${styles.dotDefault}`} aria-hidden="true" />
            {t("shops.map.legendUnvisited")}
          </span>
        </div>
      </div>

      {(isLoading || authLoading) && <Loading />}

      {!isLoading && !authLoading && shops.length === 0 && (
        <p className={styles.emptyBox}>{t("shops.map.emptyInArea")}</p>
      )}

      {shops.length > 0 && (
        <div className={styles.cardGrid}>
          {shops.map((shop) => {
            const isSelected = selectedShop?.id === shop.id;
            return (
              <article
                key={shop.id}
                className={isSelected ? `${styles.card} ${styles.cardSelected}` : styles.card}
                onClick={() => {
                  setSelectedShopId(shop.id);
                  setMapCenter([shop.latitude, shop.longitude]);
                  setMapZoom(15);
                }}
              >
                <div className={styles.cardTop}>
                  <Photo
                    src={shop.photoUrl}
                    alt=""
                    className={styles.thumb}
                    fallbackClassName={styles.thumbFallback}
                    fallback={t("shops.list.noPhoto")}
                  />
                  <div className={styles.cardBody}>
                    <div className={styles.badges}>
                      {shop.status !== "active" && <Badge>{t(`shops.statusBadge.${shop.status}`)}</Badge>}
                      {shop.closedAt && <Badge>{t("shops.closedBadge")}</Badge>}
                    </div>
                    <h2 className={styles.shopName}>
                      <Link to={`/shops/${shop.id}`} onClick={(e) => e.stopPropagation()}>
                        {shop.name}
                      </Link>
                    </h2>
                    {shop.reviewCount > 0 && shop.averageRating !== null ? (
                      <div className={styles.ratingRow}>
                        {ratingRange && <RatingBurger value={shop.averageRating} max={ratingRange.max} />}
                        <span className={styles.reviewCount}>
                          {t("common.reviewCount", { count: shop.reviewCount })}
                        </span>
                      </div>
                    ) : (
                      <p className={styles.noReviews}>{t("shops.list.noReviewsYet")}</p>
                    )}
                  </div>
                </div>
                <div className={styles.cardFooter} onClick={(e) => e.stopPropagation()}>
                  <ShopMarkButtons
                    shopId={shop.id}
                    canMark={shop.canMark}
                    viewerMark={shop.viewerMark}
                    compact
                  />
                  <Link className={styles.detailLink} to={`/shops/${shop.id}`}>
                    {t("shops.map.openDetail")}
                  </Link>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}
