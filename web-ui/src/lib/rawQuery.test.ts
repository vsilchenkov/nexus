import { describe, expect, it } from "vitest";

import { withoutParam } from "./rawQuery";

// Запрос из боевой жалобы MCP 03.12.2026 (ТЗ §119.1): 1С отвечала 500, потому
// что шина отправляла «Code+eq+…» вместо «Code%20eq%20…».
const complaint = "$filter=Code%20eq%20'NEXUS-TEST-20261203-184127'&$select=Code&$format=json";

describe("withoutParam (§119.3)", () => {
  it.each([
    ["запрос из жалобы — без изменений", complaint, complaint],
    ["прежний __replay_of вырезается, остальное побайтно", `__replay_of=old&${complaint}`, complaint],
    ["все вхождения", "__replay_of=1&a=2&__replay_of=3", "a=2"],
    ["имя сравнивается раскодированным", "%5F%5Freplay_of=1&a=1", "a=1"],
    ["похожее имя не трогается", "__replay_ofx=2&b=2&a=1", "__replay_ofx=2&b=2&a=1"],
    [
      "?wsdl и пара с «;» не теряются",
      "wsdl&$expand=X($select=a;$top=1)&__replay_of=1",
      "wsdl&$expand=X($select=a;$top=1)",
    ],
    ["нераскодируемое имя остаётся", "%zz=1&__replay_of=2", "%zz=1"],
    ["удалять нечего — та же строка с пустыми сегментами", "a=1&&b=2", "a=1&&b=2"],
    ["всё вырезано — пусто", "__replay_of=1", ""],
    ["пустая строка", "", ""],
  ])("%s", (_name, raw, want) => {
    expect(withoutParam(raw, "__replay_of")).toBe(want);
  });

  it("в отличие от URLSearchParams не превращает %20 в «+»", () => {
    expect(new URLSearchParams(complaint).toString()).toContain("Code+eq+");
    expect(withoutParam(complaint, "__replay_of")).toContain("Code%20eq%20");
  });
});
