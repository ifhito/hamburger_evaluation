// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import "../../../lib/i18n";
import { byText, cleanup, click, eventually, mount, need } from "../../../test/dom";
import { ShopLocationPicker } from "./ShopLocationPicker";

const resolveUrl = vi.hoisted(() => vi.fn());
const searchPlaces = vi.hoisted(() => vi.fn());

vi.mock("../hooks/useShopMap", () => ({
  resolveCoordinatesFromMapUrl: (...args: unknown[]) => resolveUrl(...args),
  searchLocationCandidates: (...args: unknown[]) => searchPlaces(...args),
}));

afterEach(cleanup);

describe("ShopLocationPicker(Googleマップリンクからの座標自動取得とピン解除)", () => {
  it("地図リンクから位置を自動取得ボタンを押すと解決された緯度と経度を親に通知する", async () => {
    resolveUrl.mockResolvedValue({
      resolved: true,
      latitude: 35.681236,
      longitude: 139.767125,
    });
    const onChange = vi.fn();

    const page = await mount(
      <ShopLocationPicker
        mapUrl="https://maps.app.goo.gl/sample"
        coordinates={null}
        onChange={onChange}
      />,
    );

    await click(need(byText(page, "button", "Get location from map link"), "自動取得ボタン"));
    await eventually(() =>
      expect(onChange).toHaveBeenCalledWith({ latitude: 35.681236, longitude: 139.767125 }),
    );
  });

  it("設定済みの座標があるときにピンを外すボタンを押すと null を通知する", async () => {
    const onChange = vi.fn();
    const page = await mount(
      <ShopLocationPicker
        mapUrl=""
        coordinates={{ latitude: 35.681236, longitude: 139.767125 }}
        onChange={onChange}
      />,
    );

    expect(page.textContent).toContain("35.68124");
    await click(need(byText(page, "button", "Remove pin"), "ピン解除ボタン"));
    expect(onChange).toHaveBeenCalledWith(null);
  });
});
