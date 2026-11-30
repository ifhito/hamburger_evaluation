import { useEffect, useRef } from "react";
import * as L from "leaflet";
import "leaflet/dist/leaflet.css";
import styles from "./shopMapCanvas.module.css";

export type MapPinTone = "default" | "visited" | "want_to_go" | "picker";

export interface ShopMapPin {
  id: string;
  name: string;
  latitude: number;
  longitude: number;
  tone: MapPinTone;
}

interface ShopMapCanvasProps {
  pins: ShopMapPin[];
  selectedPinId?: string | null;
  center?: [number, number];
  zoom?: number;
  fitToPinsKey?: string;
  interactivePicker?: boolean;
  ariaLabel: string;
  selectPinAria?: (name: string) => string;
  size?: "standard" | "compact";
  onSelectPin?: (id: string) => void;
  onMapClick?: (latitude: number, longitude: number) => void;
  onPickerDragEnd?: (latitude: number, longitude: number) => void;
  onViewportChange?: (bounds: { south: number; west: number; north: number; east: number }) => void;
}

// 東京駅周辺を初期表示の中心にする。
const DEFAULT_CENTER: [number, number] = [35.681236, 139.767125];
const DEFAULT_ZOOM = 12;

function clampLat(lat: number): number {
  return Math.max(-90, Math.min(90, lat));
}

function clampLng(lng: number): number {
  return Math.max(-180, Math.min(180, lng));
}

function buildPinSvg(tone: MapPinTone, isSelected: boolean): string {
  const fill =
    tone === "visited"
      ? "#15803d"
      : tone === "want_to_go"
        ? "#1d4ed8"
        : tone === "picker"
          ? "#111111"
          : "#e05c00";
  const badge =
    tone === "visited"
      ? `<path d="M12.5 16.5l3 3 6-6.5" stroke="#ffffff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`
      : tone === "want_to_go"
        ? `<path d="M17 10.8l1.8 3.6 4 .6-2.9 2.8.7 4-3.6-1.9-3.6 1.9.7-4-2.9-2.8 4-.6z" fill="#ffffff"/>`
        : `<circle cx="17" cy="16" r="4.5" fill="#ffffff"/>`;
  const ring = isSelected
    ? `<circle cx="17" cy="16" r="14.5" fill="none" stroke="#e9b824" stroke-width="3"/>`
    : "";
  return `<svg width="34" height="42" viewBox="0 0 34 42" aria-hidden="true">${ring}<path d="M17 2C9.8 2 4 7.8 4 15c0 9.4 13 24 13 24s13-14.6 13-24C30 7.8 24.2 2 17 2z" fill="${fill}" stroke="#ffffff" stroke-width="2"/>${badge}</svg>`;
}

function createPinIcon(tone: MapPinTone, isSelected: boolean): L.DivIcon {
  return L.divIcon({
    className: isSelected ? `${styles.pinIcon} ${styles.pinIconSelected}` : styles.pinIcon,
    html: buildPinSvg(tone, isSelected),
    iconSize: [34, 42],
    iconAnchor: [17, 42],
  });
}

// OpenStreetMap + Leaflet による共有地図キャンバス。
// ショップ検索マップ・プロフィールのマイマップ・詳細ミニマップ・座標ピッカーで共用する。
export function ShopMapCanvas({
  pins,
  selectedPinId = null,
  center,
  zoom = DEFAULT_ZOOM,
  fitToPinsKey,
  interactivePicker = false,
  ariaLabel,
  selectPinAria,
  size = "standard",
  onSelectPin,
  onMapClick,
  onPickerDragEnd,
  onViewportChange,
}: ShopMapCanvasProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<L.Map | null>(null);
  const layerRef = useRef<L.LayerGroup | null>(null);
  const lastFitKeyRef = useRef<string | undefined>(undefined);
  const programmaticMoveRef = useRef(false);

  const callbacksRef = useRef({ onSelectPin, onMapClick, onPickerDragEnd, onViewportChange });
  useEffect(() => {
    callbacksRef.current = { onSelectPin, onMapClick, onPickerDragEnd, onViewportChange };
  }, [onSelectPin, onMapClick, onPickerDragEnd, onViewportChange]);

  useEffect(() => {
    const el = containerRef.current;
    if (!el || mapRef.current) return;

    const initialCenter = center ?? DEFAULT_CENTER;
    programmaticMoveRef.current = true;
    const map = L.map(el, {
      center: initialCenter,
      zoom,
      scrollWheelZoom: true,
      maxBounds: [
        [-85, -180],
        [85, 180],
      ],
      maxBoundsViscosity: 0.9,
    });
    programmaticMoveRef.current = false;

    L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", {
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors',
      maxZoom: 19,
      noWrap: true,
    }).addTo(map);

    const group = L.layerGroup().addTo(map);
    mapRef.current = map;
    layerRef.current = group;

    map.on("click", (ev) => {
      callbacksRef.current.onMapClick?.(
        Number(clampLat(ev.latlng.lat).toFixed(6)),
        Number(clampLng(ev.latlng.lng).toFixed(6)),
      );
    });

    const emitBounds = () => {
      if (programmaticMoveRef.current || !callbacksRef.current.onViewportChange) return;
      const b = map.getBounds();
      if (!b.isValid()) return;
      const south = clampLat(b.getSouth());
      const north = clampLat(b.getNorth());
      const west = clampLng(b.getWest());
      const east = clampLng(b.getEast());
      if (south > north || west > east) return;
      callbacksRef.current.onViewportChange({ south, west, north, east });
    };
    map.on("moveend", emitBounds);

    return () => {
      group.remove();
      map.remove();
      layerRef.current = null;
      mapRef.current = null;
    };
    // 初期化はマウント時の 1 回のみ行い、以降の座標変更は下の effect で反映する。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 明示的な center 変更(エリア検索や現在地移動・カード選択)に追従する。利用者自身のパン操作と区別するためフラグを立てる。
  const centerLat = center?.[0];
  const centerLng = center?.[1];
  useEffect(() => {
    const map = mapRef.current;
    if (!map || centerLat === undefined || centerLng === undefined) return;
    programmaticMoveRef.current = true;
    try {
      map.setView([centerLat, centerLng], zoom, { animate: false });
    } finally {
      programmaticMoveRef.current = false;
    }
  }, [centerLat, centerLng, zoom]);

  // ピンの再描画と、初回データ到着時の表示範囲の自動調整を行う。
  useEffect(() => {
    const map = mapRef.current;
    const group = layerRef.current;
    if (!map || !group) return;

    group.clearLayers();
    for (const pin of pins) {
      const isSelected = pin.id === selectedPinId;
      const marker = L.marker([pin.latitude, pin.longitude], {
        icon: createPinIcon(pin.tone, isSelected),
        draggable: interactivePicker && pin.tone === "picker",
        title: pin.name,
        zIndexOffset: isSelected ? 900 : 0,
      });
      marker.on("click", () => {
        callbacksRef.current.onSelectPin?.(pin.id);
      });
      if (interactivePicker && pin.tone === "picker") {
        marker.on("dragend", () => {
          const pos = marker.getLatLng();
          callbacksRef.current.onPickerDragEnd?.(
            Number(clampLat(pos.lat).toFixed(6)),
            Number(clampLng(pos.lng).toFixed(6)),
          );
        });
      }
      marker.addTo(group);
    }

    if (fitToPinsKey && fitToPinsKey !== lastFitKeyRef.current && pins.length > 0) {
      lastFitKeyRef.current = fitToPinsKey;
      const el = containerRef.current;
      programmaticMoveRef.current = true;
      try {
        if (pins.length === 1 || !el || el.clientWidth === 0 || el.clientHeight === 0) {
          map.setView([pins[0].latitude, pins[0].longitude], pins.length === 1 ? 15 : 12, {
            animate: false,
          });
        } else {
          const bounds = L.latLngBounds(pins.map((p) => [p.latitude, p.longitude] as [number, number]));
          if (bounds.isValid()) {
            map.fitBounds(bounds, { padding: [36, 36], maxZoom: 15, animate: false });
          }
        }
      } finally {
        programmaticMoveRef.current = false;
      }
    }
  }, [pins, selectedPinId, fitToPinsKey, interactivePicker]);

  return (
    <div className={styles.wrapper}>
      <div
        ref={containerRef}
        role="region"
        aria-label={ariaLabel}
        className={size === "compact" ? `${styles.canvas} ${styles.canvasCompact}` : styles.canvas}
      />
      {onSelectPin && pins.length > 0 && (
        <div className={styles.srPinList}>
          {pins.map((pin) => (
            <button
              key={pin.id}
              type="button"
              onClick={() => onSelectPin(pin.id)}
              aria-pressed={pin.id === selectedPinId}
            >
              {selectPinAria ? selectPinAria(pin.name) : pin.name}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
