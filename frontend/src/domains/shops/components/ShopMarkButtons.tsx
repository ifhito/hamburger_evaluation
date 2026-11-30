import { useState } from "react";
import { useLocation } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { ApiError } from "../../../api/client/buildApiClient";
import { useShopMarkMutations } from "../hooks/useShopMutations";
import { Alert } from "../../../components/ui/Alert";
import { TextLink } from "../../../components/ui/TextLink";
import type { ShopMark } from "../api/types";
import styles from "./shopMarkButtons.module.css";

interface ShopMarkButtonsProps {
  shopId: string;
  canMark: boolean;
  viewerMark: ShopMark | null | undefined;
  manualMark?: ShopMark | null;
  showSignInPrompt?: boolean;
  compact?: boolean;
}

// ショップに対する「行った」「行きたい」をワンタップで切り替え・解除するボタン群。
// 記録できるかどうか(canMark)と現在の実効ステータス(viewerMark)はすべて backend が返した値を使う。
export function ShopMarkButtons({
  shopId,
  canMark,
  viewerMark,
  manualMark,
  showSignInPrompt = false,
  compact = false,
}: ShopMarkButtonsProps) {
  const { t } = useTranslation();
  const location = useLocation();
  const { setMark, clearMark } = useShopMarkMutations();
  const [busy, setBusy] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | string[] | null>(null);
  const [autoVisitedNotice, setAutoVisitedNotice] = useState(false);

  if (!canMark) {
    if (!showSignInPrompt) return null;
    return (
      <p className={styles.signInRow}>
        <TextLink to="/signin" state={{ from: location.pathname + location.search }}>
          {t("shops.mark.signInPrompt")}
        </TextLink>
      </p>
    );
  }

  const isVisited = viewerMark === "visited";
  const isWantToGo = viewerMark === "want_to_go";

  const handleToggle = async (target: ShopMark) => {
    if (busy) return;
    setBusy(true);
    setErrorMsg(null);
    setAutoVisitedNotice(false);
    try {
      const shouldClear =
        (manualMark !== undefined && manualMark === target) ||
        (manualMark === undefined && viewerMark === target);
      if (shouldClear) {
        const next = await clearMark(shopId);
        if (target === "visited" && next.viewerVisited && next.manualMark === null) {
          setAutoVisitedNotice(true);
        }
      } else {
        const next = await setMark(shopId, target);
        if (target === "want_to_go" && next.viewerVisited) {
          setAutoVisitedNotice(true);
        }
      }
    } catch (e) {
      setErrorMsg(e instanceof ApiError ? e.messages : t("shops.mark.saveError"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className={compact ? styles.compactWrap : styles.wrap}>
      <div className={styles.buttons}>
        <button
          type="button"
          disabled={busy}
          aria-pressed={isVisited}
          onClick={() => void handleToggle("visited")}
          className={isVisited ? `${styles.chip} ${styles.chipVisited}` : styles.chip}
        >
          {isVisited ? t("shops.mark.visitedActive") : t("shops.mark.visited")}
        </button>
        <button
          type="button"
          disabled={busy}
          aria-pressed={isWantToGo}
          onClick={() => void handleToggle("want_to_go")}
          className={isWantToGo ? `${styles.chip} ${styles.chipWant}` : styles.chip}
        >
          {isWantToGo ? t("shops.mark.wantToGoActive") : t("shops.mark.wantToGo")}
        </button>
      </div>
      {autoVisitedNotice && <p className={styles.hint}>{t("shops.mark.reviewedAutoHint")}</p>}
      {errorMsg && <Alert message={errorMsg} />}
    </div>
  );
}
