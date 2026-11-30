import { useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ApiError } from "../../../api/client/buildApiClient";
import { ShopMapCanvas } from "../../../components/ShopMapCanvas";
import { Button } from "../../../components/ui/Button";
import {
  resolveCoordinatesFromMapUrl,
  searchLocationCandidates,
} from "../hooks/useShopMap";
import type { LocationCandidate } from "../api/types";
import styles from "./shopLocationPicker.module.css";

interface ShopLocationPickerProps {
  mapUrl: string;
  coordinates: { latitude: number; longitude: number } | null;
  onChange: (next: { latitude: number; longitude: number } | null) => void;
}

// ショップ新規追加・管理者編集画面でピンの緯度・経度を指定する入力コンポーネント。
// 親の <form> の中に配置されるため、内部では <form> を入れ子にせず type="button" と Enter キー処理を使う。
export function ShopLocationPicker({
  mapUrl,
  coordinates,
  onChange,
}: ShopLocationPickerProps) {
  const { t } = useTranslation();
  const [placeQuery, setPlaceQuery] = useState("");
  const [candidates, setCandidates] = useState<LocationCandidate[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [isResolving, setIsResolving] = useState(false);
  const [feedback, setFeedback] = useState<{ tone: "info" | "error"; text: string } | null>(null);
  const [mapCenter, setMapCenter] = useState<[number, number] | undefined>(
    coordinates ? [coordinates.latitude, coordinates.longitude] : undefined,
  );

  const selectPosition = (lat: number, lng: number) => {
    setFeedback(null);
    setMapCenter([lat, lng]);
    onChange({ latitude: lat, longitude: lng });
  };

  const handleResolveFromUrl = async () => {
    if (!mapUrl.trim() || isResolving) return;
    setIsResolving(true);
    setFeedback(null);
    try {
      const res = await resolveCoordinatesFromMapUrl(mapUrl);
      if (res.resolved && res.latitude !== null && res.longitude !== null) {
        selectPosition(res.latitude, res.longitude);
        setFeedback({ tone: "info", text: t("shops.picker.resolvedSuccess") });
      } else {
        setFeedback({ tone: "error", text: t("shops.picker.resolvedNotFound") });
      }
    } catch (e) {
      const msg = e instanceof ApiError ? e.messages.join(" / ") : t("shops.picker.resolvedNotFound");
      setFeedback({ tone: "error", text: msg });
    } finally {
      setIsResolving(false);
    }
  };

  const handleSearchPlace = async () => {
    const trimmed = placeQuery.trim();
    if (!trimmed || isSearching) return;
    setIsSearching(true);
    setFeedback(null);
    try {
      const items = await searchLocationCandidates(trimmed);
      setCandidates(items);
      if (items.length === 0) {
        setFeedback({ tone: "error", text: t("shops.map.areaNotFound") });
      } else {
        selectPosition(items[0].latitude, items[0].longitude);
      }
    } catch (e) {
      const msg = e instanceof ApiError ? e.messages.join(" / ") : t("shops.map.areaError");
      setFeedback({ tone: "error", text: msg });
    } finally {
      setIsSearching(false);
    }
  };

  const handleSearchKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      void handleSearchPlace();
    }
  };

  const pins = coordinates
    ? [
        {
          id: "picker",
          name: t("shops.picker.label"),
          latitude: coordinates.latitude,
          longitude: coordinates.longitude,
          tone: "picker" as const,
        },
      ]
    : [];

  const activeCenter: [number, number] | undefined =
    mapCenter ?? (coordinates ? [coordinates.latitude, coordinates.longitude] : undefined);

  return (
    <div className={styles.field}>
      <div className={styles.labelRow}>
        <span className={styles.label}>{t("shops.picker.label")}</span>
        <span className={styles.optional}>{t("shops.admin.optional")}</span>
      </div>
      <p className={styles.hint}>{t("shops.picker.hint")}</p>

      <div className={styles.controls}>
        <input
          type="text"
          aria-label={t("shops.picker.searchPlaceholder")}
          className={styles.searchInput}
          value={placeQuery}
          onChange={(e) => setPlaceQuery(e.target.value)}
          onKeyDown={handleSearchKeyDown}
          placeholder={t("shops.picker.searchPlaceholder")}
        />
        <Button
          type="button"
          variant="secondary"
          isLoading={isSearching}
          onClick={() => void handleSearchPlace()}
        >
          {t("shops.picker.searchButton")}
        </Button>
        {mapUrl.trim() !== "" && (
          <Button
            type="button"
            variant="secondary"
            isLoading={isResolving}
            onClick={() => void handleResolveFromUrl()}
          >
            {isResolving ? t("shops.picker.resolving") : t("shops.picker.resolveFromUrl")}
          </Button>
        )}
      </div>

      {candidates.length > 1 && (
        <div className={styles.candidateList}>
          {candidates.map((cand, idx) => (
            <button
              key={`${cand.latitude}-${cand.longitude}-${idx}`}
              type="button"
              className={styles.candidateBtn}
              onClick={() => selectPosition(cand.latitude, cand.longitude)}
            >
              {cand.displayName}
            </button>
          ))}
        </div>
      )}

      {feedback && (
        <p className={feedback.tone === "error" ? styles.errorText : styles.infoText}>
          {feedback.text}
        </p>
      )}

      <ShopMapCanvas
        pins={pins}
        center={activeCenter}
        zoom={coordinates ? 16 : 12}
        size="compact"
        interactivePicker
        ariaLabel={t("shops.picker.label")}
        onMapClick={selectPosition}
        onPickerDragEnd={selectPosition}
      />

      <div className={styles.statusBar}>
        {coordinates ? (
          <>
            <span className={styles.coordsText}>
              {t("shops.picker.coordinatesSelected", {
                lat: coordinates.latitude.toFixed(5),
                lng: coordinates.longitude.toFixed(5),
              })}
            </span>
            <button
              type="button"
              className={styles.clearBtn}
              onClick={() => {
                setFeedback(null);
                onChange(null);
              }}
            >
              {t("shops.picker.clearPin")}
            </button>
          </>
        ) : (
          <span className={styles.mutedText}>{t("shops.picker.noPinYet")}</span>
        )}
      </div>
    </div>
  );
}
