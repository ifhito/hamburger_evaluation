import useSWR from "swr";
import { userApiClient } from "../api/userApiClient";
import type { UserMapResponse } from "../api/types";

// 対象ユーザーのマイマップ一覧を取得する。本人の閲覧時だけ「行きたい」が含まれるため、viewerId もキーに含める。
export function useUserMap(
  userId: string | undefined,
  viewerId: string | null,
  options?: { enabled?: boolean },
) {
  const enabled = options?.enabled ?? true;
  const key = enabled && userId ? (["/shops-user-map", userId, viewerId] as const) : null;
  return useSWR(key, async ([, targetId]) => {
    const res = await userApiClient.get<UserMapResponse>(`/users/${targetId}/map`);
    return res.data;
  });
}
