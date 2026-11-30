import { useState } from "react";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { ShopMapCanvas, type ShopMapPin } from "../../../components/ShopMapCanvas";
import { Alert } from "../../../components/ui/Alert";
import { Badge } from "../../../components/ui/Badge";
import { LinkButton } from "../../../components/ui/LinkButton";
import { Photo } from "../../../components/ui/Photo";
import { Loading } from "../../../components/ui/states";
import { ShopMarkButtons } from "../../shops/components/ShopMarkButtons";
import { useUserMap } from "../hooks/useUserMap";
import styles from "./userMapSection.module.css";

interface UserMapSectionProps {
  userId: string;
  username: string;
  viewerId: string | null;
  enabled: boolean;
}

// プロフィール画面に表示するマイマップセクション。
// 閲覧者が管理権限を持つか(canManageMarks)と「行きたい」件数の返却有無はすべて backend が決める。
export function UserMapSection({ userId, username, viewerId, enabled }: UserMapSectionProps) {
  const { t } = useTranslation();
  const { data, isLoading, error } = useUserMap(userId, viewerId, { enabled });
  const [tab, setTab] = useState<"all" | "visited" | "want_to_go">("all");
  const [selectedShopId, setSelectedShopId] = useState<string | null>(null);
  const [focusCenter, setFocusCenter] = useState<[number, number] | undefined>(undefined);

  if (isLoading) {
    return (
      <section className={styles.section}>
        <Loading />
      </section>
    );
  }
  if (error) {
    return (
      <section className={styles.section}>
        <Alert message={t("users.map.loadError")} />
      </section>
    );
  }
  if (!data) return null;

  const canManage = data.canManageMarks;
  const activeTab = !canManage ? "visited" : tab;

  const filtered = data.shops.filter((item) => {
    if (activeTab === "visited") return item.visitStatus === "visited";
    if (activeTab === "want_to_go") return item.visitStatus === "want_to_go";
    return true;
  });

  const pinnedItems = filtered.filter(
    (item): item is typeof item & { latitude: number; longitude: number } =>
      item.latitude !== null && item.longitude !== null,
  );
  const unpinnedCount = filtered.length - pinnedItems.length;

  const pins: ShopMapPin[] = pinnedItems.map((item) => ({
    id: item.id,
    name: item.name,
    latitude: item.latitude,
    longitude: item.longitude,
    tone: item.visitStatus === "want_to_go" ? "want_to_go" : "visited",
  }));

  const heading = canManage
    ? t("users.map.headingOwner")
    : t("users.map.headingPublic", { username });

  return (
    <section className={styles.section}>
      <div className={styles.head}>
        <div>
          <h2 className={styles.heading}>{heading}</h2>
          {canManage && <p className={styles.privateHint}>{t("users.map.privateHint")}</p>}
        </div>
        {canManage && (
          <LinkButton variant="secondary" to="/shops/map">
            {t("users.map.exploreMapCta")}
          </LinkButton>
        )}
      </div>

      {canManage ? (
        <div className={styles.tabs} role="group">
          <button
            type="button"
            aria-pressed={activeTab === "all"}
            className={activeTab === "all" ? `${styles.tab} ${styles.tabActive}` : styles.tab}
            onClick={() => setTab("all")}
          >
            {t("users.map.allTab", { count: data.shops.length })}
          </button>
          <button
            type="button"
            aria-pressed={activeTab === "visited"}
            className={activeTab === "visited" ? `${styles.tab} ${styles.tabActive}` : styles.tab}
            onClick={() => setTab("visited")}
          >
            {t("users.map.visitedTab", { count: data.visitedCount })}
          </button>
          <button
            type="button"
            aria-pressed={activeTab === "want_to_go"}
            className={activeTab === "want_to_go" ? `${styles.tab} ${styles.tabActive}` : styles.tab}
            onClick={() => setTab("want_to_go")}
          >
            {t("users.map.wantToGoTab", { count: data.wantToGoCount ?? 0 })}
          </button>
        </div>
      ) : (
        <p className={styles.publicCount}>
          {t("users.map.visitedTab", { count: data.visitedCount })}
        </p>
      )}

      {data.shops.length === 0 ? (
        <p className={styles.emptyBox}>
          {canManage ? t("users.map.emptyOwner") : t("users.map.emptyPublic")}
        </p>
      ) : (
        <>
          {pins.length > 0 && (
            <ShopMapCanvas
              pins={pins}
              selectedPinId={selectedShopId}
              center={focusCenter}
              zoom={focusCenter ? 15 : 12}
              fitToPinsKey={`${userId}-${activeTab}-${pins.length}`}
              ariaLabel={heading}
              selectPinAria={(name) => t("shops.map.selectShopAria", { name })}
              onSelectPin={(id) => setSelectedShopId(id)}
            />
          )}

          {unpinnedCount > 0 && (
            <p className={styles.unpinnedNotice}>
              {t("users.map.unpinnedNotice", { count: unpinnedCount })}
            </p>
          )}

          <div className={styles.list}>
            {filtered.map((item) => {
              const isSelected = item.id === selectedShopId;
              return (
                <article
                  key={item.id}
                  className={isSelected ? `${styles.card} ${styles.cardSelected}` : styles.card}
                  onClick={() => {
                    setSelectedShopId(item.id);
                    if (item.latitude !== null && item.longitude !== null) {
                      setFocusCenter([item.latitude, item.longitude]);
                    }
                  }}
                >
                  <div className={styles.cardMain}>
                    <Photo
                      src={item.photoUrl}
                      alt=""
                      className={styles.thumb}
                      fallbackClassName={styles.thumbFallback}
                      fallback={t("users.detail.noPhoto")}
                    />
                    <div className={styles.info}>
                      <div className={styles.statusRow}>
                        <span
                          className={
                            item.visitStatus === "want_to_go"
                              ? `${styles.statusPill} ${styles.statusWant}`
                              : `${styles.statusPill} ${styles.statusVisited}`
                          }
                        >
                          {item.visitStatus === "want_to_go"
                            ? t("shops.mark.wantToGoActive")
                            : t("shops.mark.visitedActive")}
                        </span>
                        {item.closedAt && <Badge>{t("shops.closedBadge")}</Badge>}
                      </div>
                      <h3 className={styles.shopTitle}>
                        <Link to={`/shops/${item.id}`} onClick={(e) => e.stopPropagation()}>
                          {item.name}
                        </Link>
                      </h3>
                      <div className={styles.subMeta}>
                        {item.userReviewCount > 0 && (
                          <span>
                            {t("users.map.userReviewCount", { count: item.userReviewCount })}
                            {item.userAvgRating !== null ? ` (★ ${item.userAvgRating.toFixed(1)})` : ""}
                          </span>
                        )}
                        {item.latestReviewId && (
                          <Link
                            to={`/reviews/${item.latestReviewId}`}
                            className={styles.reviewLink}
                            onClick={(e) => e.stopPropagation()}
                          >
                            {t("users.map.openLatestReview")}
                          </Link>
                        )}
                      </div>
                    </div>
                  </div>
                  {canManage && (
                    <div className={styles.cardActions} onClick={(e) => e.stopPropagation()}>
                      <ShopMarkButtons
                        shopId={item.id}
                        canMark={canManage}
                        viewerMark={item.visitStatus}
                        manualMark={item.manualMark}
                        compact
                      />
                    </div>
                  )}
                </article>
              );
            })}
          </div>
        </>
      )}
    </section>
  );
}
