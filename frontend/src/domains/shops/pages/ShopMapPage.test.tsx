// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import "../../../lib/i18n";
import { byText, cleanup, click, eventually, mount, need, type } from "../../../test/dom";
import type { MapShop } from "../api/types";
import ShopMapPage from "./ShopMapPage";

const setMark = vi.hoisted(() => vi.fn());
const clearMark = vi.hoisted(() => vi.fn());
const searchCandidates = vi.hoisted(() => vi.fn());
const mapState = vi.hoisted(() => ({
  user: { id: "u1", username: "alice" } as { id: string; username: string } | null,
  shops: [] as MapShop[],
}));

vi.mock("../../auth/AuthProvider", () => ({
  useAuth: () => ({ user: mapState.user, isLoading: false }),
}));
vi.mock("../../reviews/hooks/useRatingRange", () => ({
  useRatingRange: () => ({ min: 1, max: 5 }),
}));
vi.mock("../hooks/useShopMutations", () => ({
  useShopMarkMutations: () => ({ setMark, clearMark }),
}));
vi.mock("../hooks/useShopMap", () => ({
  useMapShops: () => ({ data: mapState.shops, isLoading: false, error: undefined }),
  searchLocationCandidates: (...args: unknown[]) => searchCandidates(...args),
}));

beforeEach(() => {
  vi.resetAllMocks();
  mapState.user = { id: "u1", username: "alice" };
  mapState.shops = [
    {
      id: "s1",
      name: "Shibuya Craft Burger",
      status: "active",
      mapUrl: null,
      closedAt: null,
      latitude: 35.658034,
      longitude: 139.701636,
      photoUrl: null,
      averageRating: 4.5,
      reviewCount: 3,
      canMark: true,
      viewerMark: "visited",
      viewerVisited: true,
    },
    {
      id: "s2",
      name: "Harajuku Grill",
      status: "active",
      mapUrl: null,
      closedAt: null,
      latitude: 35.670168,
      longitude: 139.702687,
      photoUrl: null,
      averageRating: null,
      reviewCount: 0,
      canMark: true,
      viewerMark: null,
      viewerVisited: false,
    },
  ];
});
afterEach(cleanup);

describe("ShopMapPage(地図から店舗を検索し、訪問状態を管理する画面)", () => {
  it("店舗カードと地図を表示し、行ったフィルタで訪問済み店舗だけに絞り込める", async () => {
    const page = await mount(
      <MemoryRouter>
        <ShopMapPage />
      </MemoryRouter>,
    );

    expect(page.textContent).toContain("Shibuya Craft Burger");
    expect(page.textContent).toContain("Harajuku Grill");

    const filterGroup = need(page.querySelector('[role="group"]'), "フィルタボタン群");
    await click(need(byText(filterGroup, "button", "Visited"), "行ったフィルタ"));

    expect(page.textContent).toContain("Shibuya Craft Burger");
    expect(page.textContent).not.toContain("Harajuku Grill");
  });

  it("未訪問の店舗カードからワンタップで行きたいを記録できる", async () => {
    setMark.mockResolvedValue({
      shopId: "s2",
      viewerMark: "want_to_go",
      manualMark: "want_to_go",
      viewerVisited: false,
    });
    const page = await mount(
      <MemoryRouter>
        <ShopMapPage />
      </MemoryRouter>,
    );

    const cards = page.querySelectorAll("article");
    const secondCard = cards[1];
    await click(need(byText(secondCard, "button", "Want to go"), "行きたいボタン"));

    await eventually(() => expect(setMark).toHaveBeenCalledWith("s2", "want_to_go"));
  });

  it("エリア検索を実行すると候補の地名を取得して地図の中心を移動する", async () => {
    searchCandidates.mockResolvedValue([
      { displayName: "渋谷駅", latitude: 35.658034, longitude: 139.701636 },
    ]);
    const page = await mount(
      <MemoryRouter>
        <ShopMapPage />
      </MemoryRouter>,
    );

    const areaInput = need(
      page.querySelector<HTMLInputElement>('input[placeholder*="Shibuya"]'),
      "エリア入力欄",
    );
    await type(areaInput, "渋谷駅");
    await click(need(byText(page, "button", "Move"), "エリア移動ボタン"));

    await eventually(() => expect(searchCandidates).toHaveBeenCalledWith("渋谷駅"));
  });
});
