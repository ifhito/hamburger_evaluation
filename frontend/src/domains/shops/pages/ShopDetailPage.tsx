import type { ReactNode } from "react";
import { useLocation, useParams, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useAuth } from "../../auth/AuthProvider";
import { useShopDetail } from "../hooks/useShops";
import { useRatingRange } from "../../reviews/hooks/useRatingRange";
import { ApiError } from "../../../api/client/buildApiClient";
import { isHttpUrl } from "../../../lib/url";
import { Alert } from "../../../components/ui/Alert";
import { Badge } from "../../../components/ui/Badge";
import { LinkButton } from "../../../components/ui/LinkButton";
import { Photo } from "../../../components/ui/Photo";
import { TextLink } from "../../../components/ui/TextLink";
import { RatingSummary } from "../../../components/ui/RatingBurger";
import { EmptyState, Loading, NotFound } from "../../../components/ui/states";
import { Layout } from "../../../components/Layout";
import { ShopMapCanvas } from "../../../components/ShopMapCanvas";
import { ShopMarkButtons } from "../components/ShopMarkButtons";
import { ShopReviewCard } from "../components/ShopReviewCard";
import styles from "./shopDetail.module.css";
import textLinkStyles from "../../../components/ui/textLink.module.css";

// ショップ詳細(design/redesign/shop-detail.html)。「レビューを書く」を出すかは backend が返す can_review だけで
// 決める(閲覧者が誰かを frontend が判断しない)。審査待ち・却下の札と理由は、返された状態をそのまま出す。
export default function ShopDetailPage() {
  const { t } = useTranslation();
  const { id } = useParams<{ id: string }>();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const backTo = searchParams.get("from") === "record" ? "/record" : "/shops";
  const { user, isLoading: authLoading } = useAuth();
  const ratingRange = useRatingRange();
  // canReview は閲覧者ごとに違うので、認証状態が確定してから取得する
  const { data: shop, isLoading, error } = useShopDetail(id, user?.id ?? null, { enabled: !authLoading });

  if (isLoading || authLoading) {
    return (
      <Layout>
        <Loading />
      </Layout>
    );
  }
  if ((error instanceof ApiError && error.status === 404) || (!error && !shop)) {
    return (
      <Layout>
        <NotFound action={<LinkButton to={backTo}>{t("shops.detail.backToShopsAction")}</LinkButton>} />
      </Layout>
    );
  }
  if (error || !shop) {
    return (
      <Layout>
        <div className={styles.container}>
          <TextLink to={backTo}>{t("shops.detail.backToShops")}</TextLink>
          <Alert message={t("shops.list.loadError")} />
        </div>
      </Layout>
    );
  }

  // 「レビューを書く」は can_review が true のときだけ。サインインしていなければ、サインインへの案内に替える
  // (デザインの案。can_review は匿名では常に false なので、その場合だけ出る)。
  const cta: ReactNode = shop.canReview ? (
    <LinkButton variant="primary" to={`/reviews/new?shop_id=${shop.id}`}>
      {t("shops.detail.writeReview")}
    </LinkButton>
  ) : !user ? (
    <TextLink to="/signin" state={{ from: location.pathname + location.search }}>
      {t("shops.detail.signInToReview")}
    </TextLink>
  ) : null;

  return (
    <Layout>
      <div className={styles.container}>
        <TextLink to={backTo}>{t("shops.detail.backToShops")}</TextLink>

        <div className={styles.hero}>
          <Photo
            src={shop.photoUrl}
            alt=""
            className={styles.heroPhoto}
            fallbackClassName={styles.heroNoPhoto}
            fallback={t("shops.detail.noPhotoYet")}
            lazy={false}
          />
        </div>

        <section className={styles.titleSection}>
          {shop.status !== "active" && <Badge>{t(`shops.statusBadge.${shop.status}`)}</Badge>}
          {shop.closedAt && <Badge>{t("shops.closedBadge")}</Badge>}
          <h1 className={styles.name}>{shop.name}</h1>
          {shop.mapUrl && isHttpUrl(shop.mapUrl) && (
            <a href={shop.mapUrl} target="_blank" rel="noopener noreferrer" className={textLinkStyles.textLink}>
              {t("shops.detail.viewOnMap")}
            </a>
          )}
        </section>

        {shop.canMark && (
          <div className={styles.markRow}>
            <ShopMarkButtons
              shopId={shop.id}
              canMark={Boolean(shop.canMark)}
              viewerMark={shop.viewerMark}
            />
          </div>
        )}

        {shop.latitude != null && shop.longitude != null && (
          <div className={styles.mapBlock}>
            <ShopMapCanvas
              pins={[
                {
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
                },
              ]}
              center={[shop.latitude, shop.longitude]}
              zoom={15}
              size="compact"
              ariaLabel={shop.name}
            />
          </div>
        )}

        {shop.status === "pending" && (
          <div className={styles.notice}>
            <b>{t("shops.detail.pendingNoticeTitle")}</b>
            <span>{t("shops.detail.pendingNoticeBody")}</span>
          </div>
        )}
        {shop.status === "rejected" && (
          <div className={styles.notice}>
            <b>{t("shops.detail.rejectedNoticeTitle")}</b>
            {shop.moderationNote && <span>{t("shops.detail.rejectedNoticeReason", { reason: shop.moderationNote })}</span>}
          </div>
        )}

        {shop.status !== "rejected" &&
          (shop.reviewCount > 0 ? (
            <>
              <RatingSummary value={shop.averageRating} max={ratingRange?.max} count={shop.reviewCount} action={cta} />
              <div className={styles.sectionHead}>
                <h2 className={styles.heading}>{t("shops.detail.reviewsHeading")}</h2>
                <span className={styles.count}>{t("shops.detail.newestFirst")}</span>
              </div>
              <div className={styles.grid}>
                {shop.reviews.map((review) => (
                  <ShopReviewCard key={review.id} review={review} ratingMax={ratingRange?.max} />
                ))}
              </div>
            </>
          ) : (
            <EmptyState action={cta} />
          ))}

        {shop.status === "rejected" && (
          <p className={styles.backBelow}>
            <TextLink to={backTo}>{t("shops.detail.backToShops")}</TextLink>
          </p>
        )}
      </div>
    </Layout>
  );
}
