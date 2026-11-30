// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import "../../../lib/i18n";
import { byText, cleanup, click, eventually, mount, need } from "../../../test/dom";
import type { UserMapResponse } from "../api/types";
import { UserMapSection } from "./UserMapSection";

const userMapState = vi.hoisted(() => ({
  data: undefined as UserMapResponse | undefined,
}));

vi.mock("../hooks/useUserMap", () => ({
  useUserMap: () => ({ data: userMapState.data, isLoading: false, error: undefined }),
}));
vi.mock("../../shops/hooks/useShopMutations", () => ({
  useShopMarkMutations: () => ({ setMark: vi.fn(), clearMark: vi.fn() }),
}));

beforeEach(() => {
  userMapState.data = {
    visitedCount: 1,
    wantToGoCount: 1,
    pinnedCount: 2,
    canManageMarks: true,
    shops: [
      {
        id: "s1",
        name: "Shibuya Visited Burger",
        status: "active",
        mapUrl: null,
        closedAt: null,
        latitude: 35.658034,
        longitude: 139.701636,
        photoUrl: null,
        averageRating: 4.2,
        reviewCount: 4,
        visitStatus: "visited",
        manualMark: null,
        userReviewCount: 2,
        userAvgRating: 4.5,
        lastVisitedAt: "2026-09-01T00:00:00Z",
        latestReviewId: "r1",
      },
      {
        id: "s2",
        name: "Osaka Secret Bookmark",
        status: "active",
        mapUrl: null,
        closedAt: null,
        latitude: 34.702485,
        longitude: 135.495951,
        photoUrl: null,
        averageRating: null,
        reviewCount: 0,
        visitStatus: "want_to_go",
        manualMark: "want_to_go",
        userReviewCount: 0,
        userAvgRating: null,
        lastVisitedAt: null,
        latestReviewId: null,
      },
    ],
  };
});
afterEach(cleanup);

describe("UserMapSection(プロフィールのマイマップ表示と公開範囲)", () => {
  it("本人の閲覧(canManageMarks が true)では行った・行きたいタブの切り替えと非公開案内を表示する", async () => {
    const page = await mount(
      <MemoryRouter>
        <UserMapSection userId="u1" username="alice" viewerId="u1" enabled />
      </MemoryRouter>,
    );

    expect(page.textContent).toContain("My Burger Map");
    expect(page.textContent).toContain("Shibuya Visited Burger");
    expect(page.textContent).toContain("Osaka Secret Bookmark");

    await click(need(byText(page, "button", "Want to go (1)"), "行きたいタブ"));
    await eventually(() => expect(page.textContent).not.toContain("Shibuya Visited Burger"));
    expect(page.textContent).toContain("Osaka Secret Bookmark");
  });

  it("他人の閲覧(canManageMarks が false)では行ったお店の公開マップだけを表示し、管理ボタンは出さない", async () => {
    userMapState.data = {
      visitedCount: 1,
      pinnedCount: 1,
      canManageMarks: false,
      shops: [userMapState.data!.shops[0]],
    };
    const page = await mount(
      <MemoryRouter>
        <UserMapSection userId="u1" username="alice" viewerId="u2" enabled />
      </MemoryRouter>,
    );

    expect(page.textContent).toContain("alice's Visited Burger Map");
    expect(page.textContent).toContain("Shibuya Visited Burger");
    expect(page.textContent).not.toContain("Want to go");
  });
});
