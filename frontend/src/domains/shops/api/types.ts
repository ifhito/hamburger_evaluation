import type { Review } from "../../reviews/api/types";

export type ShopStatus = "pending" | "active" | "rejected";
export type ShopMark = "visited" | "want_to_go";

export interface Shop {
  id: string;
  name: string;
  status: ShopStatus;
  // ショップの写真(そのショップで、写真つきで最も新しいレビューの写真)。写真つきのレビューがなければ null。
  photoUrl: string | null;
  // 評価の平均(小数 1 桁)。レビューがなければ null。バーガーの平均(reviews[].burger.averageRating)とは別の値。
  averageRating: number | null;
  reviewCount: number;
  // 地図へのリンク(Google マップの共有リンクなど)。未設定なら null。
  mapUrl: string | null;
  // 緯度・経度。未設定の店舗では省略または null。
  latitude?: number | null;
  longitude?: number | null;
  // 閉業した日時(ISO8601)。閉業していなければ null。status(審査の状態)とは独立した値。
  closedAt: string | null;
}

export interface ShopCreator {
  id: string;
  username: string;
}

export interface ShopDetail extends Shop {
  moderationNote: string | null;
  creator: ShopCreator | null;
  reviews: Review[];
  // 閲覧者がこの shop にレビューを書けるか。backend が返す(匿名は false)。
  canReview: boolean;
  // 閲覧者がこの shop に「行った／行きたい」を記録できるか。backend が返す。
  canMark?: boolean;
  viewerMark?: ShopMark | null;
  viewerVisited?: boolean;
}

export interface AdminShop extends Shop {
  moderationNote: string | null;
  creator: ShopCreator | null;
  // 承認・却下・閉業・再開の操作を出してよいか。backend の domain が判断して返す(frontend は status・closedAt を比較しない)。
  canApprove: boolean;
  canReject: boolean;
  canClose: boolean;
  canReopen: boolean;
}

export interface MapShop {
  id: string;
  name: string;
  status: ShopStatus;
  mapUrl: string | null;
  closedAt: string | null;
  latitude: number;
  longitude: number;
  photoUrl: string | null;
  averageRating: number | null;
  reviewCount: number;
  canMark: boolean;
  viewerMark: ShopMark | null;
  viewerVisited: boolean;
}

export interface MapBounds {
  south: number;
  west: number;
  north: number;
  east: number;
}

export interface ShopMarkState {
  shopId: string;
  viewerMark: ShopMark | null;
  manualMark: ShopMark | null;
  viewerVisited: boolean;
}

export interface LocationCandidate {
  displayName: string;
  latitude: number;
  longitude: number;
}

export interface ResolvedLocation {
  resolved: boolean;
  latitude: number | null;
  longitude: number | null;
}

export interface ShopCreateInput {
  name: string;
  mapUrl: string;
  latitude?: number | null;
  longitude?: number | null;
}

export interface ShopUpdateInput {
  name: string;
  mapUrl: string;
  latitude?: number | null;
  longitude?: number | null;
  clearLocation?: boolean;
}
