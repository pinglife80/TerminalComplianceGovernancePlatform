import { afterEach, describe, expect, it } from "vitest";
import {
  configureFormatting,
  formatCurrency,
  formatDateTime,
  formatNumber,
  resetFormatting,
  timeZoneLabel,
} from "./format";
import { buildPortalTheme } from "../app/theme";

afterEach(() => {
  resetFormatting();
});

describe("门户时区与主题格式化（NFR-I18N-01、FR-POR-02）", () => {
  it("默认按 Asia/Shanghai 展示并标注 UTC+8", () => {
    expect(formatDateTime("2026-12-21T12:00:00Z")).toBe("2026/12/21 20:00:00（UTC+8）");
    expect(timeZoneLabel("Asia/Shanghai")).toBe("UTC+8");
  });

  it("切换时区与语言后按 UTC 与英文格式展示", () => {
    configureFormatting({ locale: "en-US", timeZone: "UTC" });
    const formatted = formatDateTime("2026-12-21T12:00:00Z");
    expect(formatted).toContain("12:00:00");
    expect(formatted.endsWith("（UTC）")).toBe(true);
    expect(formatted).not.toContain("20:00:00");

    configureFormatting({ locale: "zh-CN", timeZone: "America/New_York" });
    const newYork = formatDateTime("2026-12-21T12:00:00Z");
    expect(newYork).toContain("07:00:00");
    expect(newYork).toContain("UTC-5");
  });

  it("数字与货币按当前 locale 格式化（NFR-I18N-01）", () => {
    configureFormatting({ locale: "zh-CN", timeZone: "Asia/Shanghai" });
    expect(formatNumber(1234567.89)).toBe("1,234,567.89");
    expect(formatCurrency(1234.5, "CNY")).toContain("1,234.5");
    configureFormatting({ locale: "en-US", timeZone: "UTC" });
    expect(formatNumber(1234567.89)).toBe("1,234,567.89");
    expect(formatCurrency(1234.5, "USD")).toBe("$1,234.50");
    expect(formatNumber(Number.NaN)).toBe("—");
    expect(formatCurrency(Number.POSITIVE_INFINITY, "USD")).toBe("—");
  });

  it("非法时间返回占位符", () => {
    expect(formatDateTime("not-a-date")).toBe("—");
  });

  it("非法主题色回退默认令牌，合法颜色注入页头与侧边栏", () => {
    const custom = buildPortalTheme({
      primaryColor: "#0f766e",
      headerBg: "#102a43",
      siderBg: "#0b1b3a",
    });
    expect(custom.token?.colorPrimary).toBe("#0f766e");
    expect(custom.components?.Layout?.headerBg).toBe("#102a43");
    expect(custom.components?.Menu?.darkItemSelectedBg).toBe("#0f766e");

    const fallback = buildPortalTheme({
      primaryColor: "red",
      headerBg: "not-a-color",
      siderBg: "#123",
    });
    expect(fallback.token?.colorPrimary).toBe("#1f5eff");
    expect(fallback.components?.Layout?.headerBg).toBe("#0b1b3a");
    expect(fallback.components?.Layout?.siderBg).toBe("#0b1b3a");
  });
});
