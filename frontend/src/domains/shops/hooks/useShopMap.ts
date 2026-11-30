import useSWR from "swr";
import { shopApiClient } from "../api/shopApiClient";
import type {
  LocationCandidate,
  MapBounds,
  MapShop,
  ResolvedLocation,
} from "../api/types";

export function buildMapShopsUrl(params?: { keyword?: string; bounds?: MapBounds | null }): string {
  const qs = new URLSearchParams();
  if (params?.keyword) qs.set("keyword", params.keyword);
  if (params?.bounds) {
    qs.set("south", params.bounds.south.toFixed(6));
    qs.set("west", params.bounds.west.toFixed(6));
    qs.set("north", params.bounds.north.toFixed(6));
    qs.set("east", params.bounds.east.toFixed(6));
  }
  const suffix = qs.toString();
  return suffix ? `/map/shops?${suffix}` : "/map/shops";
}

// 地図検索の一覧。閲覧者によって見える店舗と訪問状態が変わるため、キーに viewerId を含める。
export function useMapShops(
  params: { keyword?: string; bounds?: MapBounds | null },
  viewerId: string | null,
  options?: { enabled?: boolean },
) {
  const enabled = options?.enabled ?? true;
  const url = buildMapShopsUrl(params);
  const key = enabled ? (["/map/shops", url, viewerId] as const) : null;
  return useSWR(key, async ([, requestUrl]) => {
    const res = await shopApiClient.get<MapShop[]>(requestUrl);
    return res.data;
  });
}

export async function searchLocationCandidates(query: string): Promise<LocationCandidate[]> {
  const qs = new URLSearchParams({ q: query });
  const res = await shopApiClient.get<LocationCandidate[]>(`/locations/search?${qs.toString()}`);
  return res.data;
}

export async function resolveCoordinatesFromMapUrl(mapUrl: string): Promise<ResolvedLocation> {
  const res = await shopApiClient.post<ResolvedLocation>("/locations/resolve-url", { mapUrl });
  return res.data;
}
