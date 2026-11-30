// Leaflet 1.9 のうち、BurgerStack の地図描画・ピッカーコンポーネントが使用する API の型宣言。
declare module "leaflet" {
  export type LatLngTuple = [number, number];
  export type LatLngBoundsLiteral = [LatLngTuple, LatLngTuple];

  export interface LatLng {
    lat: number;
    lng: number;
  }

  export interface LatLngBounds {
    getSouth(): number;
    getWest(): number;
    getNorth(): number;
    getEast(): number;
    isValid(): boolean;
  }

  export interface LeafletMouseEvent {
    latlng: LatLng;
  }

  export interface DivIconOptions {
    className?: string;
    html?: string;
    iconSize?: [number, number];
    iconAnchor?: [number, number];
  }

  export class DivIcon {}

  export interface MapOptions {
    center?: LatLngTuple;
    zoom?: number;
    zoomControl?: boolean;
    scrollWheelZoom?: boolean;
    maxBounds?: LatLngBoundsLiteral;
    maxBoundsViscosity?: number;
  }

  export interface ZoomPanOptions {
    animate?: boolean;
  }

  export interface FitBoundsOptions {
    padding?: [number, number];
    maxZoom?: number;
    animate?: boolean;
  }

  export interface TileLayerOptions {
    attribution?: string;
    maxZoom?: number;
    noWrap?: boolean;
  }

  export class TileLayer {
    addTo(map: Map): this;
  }

  export interface MarkerOptions {
    icon?: DivIcon;
    draggable?: boolean;
    title?: string;
    keyboard?: boolean;
    zIndexOffset?: number;
  }

  export class Marker {
    addTo(target: Map | LayerGroup): this;
    setLatLng(latlng: LatLngTuple): this;
    getLatLng(): LatLng;
    setIcon(icon: DivIcon): this;
    setZIndexOffset(offset: number): this;
    on(type: "click", fn: () => void): this;
    on(type: "dragend", fn: () => void): this;
    remove(): this;
  }

  export class LayerGroup {
    addTo(map: Map): this;
    clearLayers(): this;
    remove(): this;
  }

  export class Map {
    setView(center: LatLngTuple, zoom?: number, options?: ZoomPanOptions): this;
    fitBounds(bounds: LatLngBounds | LatLngBoundsLiteral, options?: FitBoundsOptions): this;
    getBounds(): LatLngBounds;
    getZoom(): number;
    invalidateSize(): this;
    on(type: "click", fn: (event: LeafletMouseEvent) => void): this;
    on(type: "moveend" | "zoomend", fn: () => void): this;
    off(type: string, fn?: (...args: never[]) => void): this;
    remove(): this;
  }

  export function map(element: HTMLElement, options?: MapOptions): Map;
  export function tileLayer(urlTemplate: string, options?: TileLayerOptions): TileLayer;
  export function divIcon(options?: DivIconOptions): DivIcon;
  export function marker(latlng: LatLngTuple, options?: MarkerOptions): Marker;
  export function layerGroup(): LayerGroup;
  export function latLngBounds(latlngs: LatLngTuple[]): LatLngBounds;
}
