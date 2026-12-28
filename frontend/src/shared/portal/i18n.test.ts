import { afterEach, describe, expect, it } from "vitest";
import {
  COPY_KEYS,
  MESSAGES,
  PORTAL_LOCALES,
  interpolate,
  normalizeLocale,
  translate,
} from "./i18n";
import { localized, setActiveLocale, tr } from "./text";
import { EN_TEXT } from "./messages-en";

const sourceModules = import.meta.glob("../../**/*.{ts,tsx}", {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

afterEach(() => {
  setActiveLocale("zh-CN");
});

describe("门户国际化与文案覆盖（NFR-I18N-01、FR-POR-03）", () => {
  it("仅接受受支持的两种语言", () => {
    expect(normalizeLocale("zh-CN")).toBe("zh-CN");
    expect(normalizeLocale("en-US")).toBe("en-US");
    expect(normalizeLocale("en")).toBeNull();
    expect(normalizeLocale("")).toBeNull();
    expect(normalizeLocale(null)).toBeNull();
    expect([...PORTAL_LOCALES]).toEqual(["zh-CN", "en-US"]);
  });

  it("两种语言的内置文案键集合完整且导航可翻译", () => {
    for (const locale of PORTAL_LOCALES) {
      for (const key of [
        "app.title",
        "nav.devices",
        "nav.alerts",
        "page.settings",
        "header.locale",
        "header.timezone",
        "realtime.connected",
        "realtime.polling",
        "login.button",
        ...COPY_KEYS.map((item) => `portal.copyKey.${item}`),
      ]) {
        expect(MESSAGES[locale][key], `${locale}:${key}`).toBeTruthy();
      }
    }
    expect(translate("zh-CN", "nav.devices")).toBe("设备资产");
    expect(translate("en-US", "nav.devices")).toBe("Devices");
  });

  it("文案覆盖优先于内置文案与品牌名称", () => {
    const copy = {
      "zh-CN": {
        "app.title": "园区合规门户",
        "notice.banner": "计划维护窗口：周六 02:00-03:00",
      },
    };
    expect(translate("zh-CN", "app.title", { copy, brandName: "华东制造集团" })).toBe(
      "园区合规门户",
    );
    expect(translate("zh-CN", "notice.banner", { copy })).toBe(
      "计划维护窗口：周六 02:00-03:00",
    );
  });

  it("未覆盖标题时使用租户品牌名称，缺失键回退中文", () => {
    expect(translate("zh-CN", "app.title", { brandName: "ACME 合规云" })).toBe("ACME 合规云");
    expect(translate("en-US", "login.title", { brandName: "ACME Cloud" })).toBe("ACME Cloud");
    expect(translate("en-US", "app.title")).toBe(MESSAGES["en-US"]["app.title"]);
    expect(translate("en-US", "unknown.key")).toBe("unknown.key");
    expect(translate("en-US", "nav.devices", { copy: { "en-US": { "nav.devices": "" } } })).toBe(
      "Devices",
    );
  });

  it("支持占位符插值且保留未知占位符", () => {
    expect(interpolate("当前身份：{role}，区域：{region}", { role: "区域运营" })).toBe(
      "当前身份：区域运营，区域：{region}",
    );
    expect(interpolate("无占位符", { role: "x" })).toBe("无占位符");
  });

  it("业务明细英文词典覆盖完整、无中文残留且占位符一致（#306）", () => {
    const entries = Object.entries(EN_TEXT);
    expect(entries.length).toBeGreaterThan(1500);
    for (const [source, target] of entries) {
      expect(target.trim().length, source).toBeGreaterThan(0);
      expect(/[\u4e00-\u9fff]/.test(target), `${source} -> ${target}`).toBe(false);
      const sourcePlaceholders = source.match(/__p\d+__/g) ?? [];
      const targetPlaceholders = target.match(/__p\d+__/g) ?? [];
      expect(targetPlaceholders.sort(), `${source} -> ${target}`).toEqual(
        sourcePlaceholders.sort(),
      );
    }
  });

  it("中英门户词典键集合完全对齐（NFR-I18N-01）", () => {
    const zhKeys = Object.keys(MESSAGES["zh-CN"]);
    const enKeys = Object.keys(MESSAGES["en-US"]);
    expect([...zhKeys].sort()).toEqual([...enKeys].sort());
    for (const key of enKeys) {
      if (key !== "notice.banner") {
        expect(MESSAGES["en-US"][key].trim(), key).not.toBe("");
      }
      expect(/[\u4e00-\u9fff]/.test(MESSAGES["en-US"][key]), key).toBe(false);
    }
  });

  it("动态翻译前缀与 t() 静态键均在双语词典定义", () => {
    const zhKeys = new Set(Object.keys(MESSAGES["zh-CN"]));
    const enKeys = new Set(Object.keys(MESSAGES["en-US"]));
    const dynamicPrefixes = new Set<string>();
    const missingT = new Set<string>();
    for (const [file, source] of Object.entries(sourceModules)) {
      if (
        file.endsWith(".test.ts") ||
        file.endsWith(".test.tsx") ||
        file.includes("/api/generated/") ||
        file.endsWith("messages-en.ts")
      ) {
        continue;
      }
      for (const match of source.matchAll(/\bt\(\s*"((?:[^"\\]|\\.)*)"/g)) {
        if (!zhKeys.has(match[1]) || !enKeys.has(match[1])) {
          missingT.add(`${file}: ${match[1]}`);
        }
      }
      for (const match of source.matchAll(/\bt\(\s*`([A-Za-z0-9_.]+)\.\$\{/g)) {
        dynamicPrefixes.add(match[1]);
      }
    }
    expect([...missingT]).toEqual([]);
    expect([...dynamicPrefixes].sort()).toEqual([
      "nav",
      "page",
      "portal.copyKey",
      "portal.versionStatus",
      "realtime",
      "role",
    ]);
    for (const prefix of dynamicPrefixes) {
      const prefixWithDot = `${prefix}.`;
      expect([...zhKeys].some((key) => key.startsWith(prefixWithDot)), prefix).toBe(true);
      expect([...enKeys].some((key) => key.startsWith(prefixWithDot)), prefix).toBe(true);
    }
  });

  it("源码中全部 tr() 业务文案 key 均在英文词典覆盖（#306）", () => {
    const missing = new Set<string>();
    let scanned = 0;
    for (const [file, source] of Object.entries(sourceModules)) {
      if (
        file.endsWith(".test.ts") ||
        file.endsWith(".test.tsx") ||
        file.includes("/api/generated/") ||
        file.endsWith("messages-en.ts")
      ) {
        continue;
      }
      const patterns = [
        /\btr\(\s*"((?:[^"\\]|\\.)*)"/g,
        /\btr\(\s*'((?:[^'\\]|\\.)*)'/g,
        /\btr\(\s*`((?:[^`\\$]|\\.)*)`/g,
      ];
      for (const pattern of patterns) {
        for (const match of source.matchAll(pattern)) {
          scanned += 1;
          const raw = match[1];
          const key = raw.replace(/\\n/g, "\n").replace(/\\t/g, "\t").trim();
          if (key && !(key in EN_TEXT)) {
            missing.add(`${file}: ${key}`);
          }
        }
      }
    }
    expect(scanned).toBeGreaterThan(1700);
    expect([...missing]).toEqual([]);
  });

  it("localized() 包装的模块级中文文案均在英文词典覆盖（#306）", () => {
    const missing = new Set<string>();
    let scanned = 0;
    const extractLocalizedStrings = (source: string, openIndex: number): string[] => {
      const values: string[] = [];
      let depth = 0;
      let index = openIndex;
      while (index < source.length) {
        const char = source[index];
        if (char === '"' || char === "'" || char === "`") {
          const end = source.indexOf(char, index + 1);
          if (end < 0) {
            break;
          }
          const literal = source.slice(index, end + 1);
          if (!(char === "`" && literal.includes("${"))) {
            values.push(literal);
          }
          index = end + 1;
          continue;
        }
        if (char === "(") {
          depth += 1;
        } else if (char === ")") {
          depth -= 1;
          if (depth === 0) {
            break;
          }
        }
        index += 1;
      }
      return values;
    };
    for (const [file, source] of Object.entries(sourceModules)) {
      if (
        file.endsWith(".test.ts") ||
        file.endsWith(".test.tsx") ||
        file.includes("/api/generated/") ||
        file.endsWith("messages-en.ts")
      ) {
        continue;
      }
      for (const match of source.matchAll(/\blocalized\(/g)) {
        const openIndex = (match.index ?? 0) + match[0].length - 1;
        for (const literal of extractLocalizedStrings(source, openIndex)) {
          const inner = literal.slice(1, -1);
          if (!/[\u4e00-\u9fff]/.test(inner)) {
            continue;
          }
          scanned += 1;
          if (!(inner in EN_TEXT)) {
            missing.add(`${file}: ${inner}`);
          }
        }
      }
    }
    expect(scanned).toBeGreaterThan(100);
    expect([...missing]).toEqual([]);
  });

  it("业务文案翻译与模块级词典代理随 locale 动态切换（#306）", () => {
    expect(tr("设备摘要")).toBe("设备摘要");
    expect(tr("__p0__ / __p1__ 尚未产生告警。", { p0: "上海园区", p1: "R-1" })).toBe(
      "上海园区 / R-1 尚未产生告警。",
    );

    const labels = localized({ ONLINE: "在线", BLOCKED: "已阻断" });
    expect(labels.ONLINE).toBe("在线");

    setActiveLocale("en-US");
    expect(tr("设备摘要")).toBe("Device summary");
    expect(tr("__p0__ / __p1__ 尚未产生告警。", { p0: "上海园区", p1: "R-1" })).toBe(
      "上海园区 / R-1 has not generated an alert yet.",
    );
    expect(labels.ONLINE).toBe("Online");
    expect(labels.BLOCKED).toBe("Blocked");
    expect(tr("unknown.business.key")).toBe("unknown.business.key");
  });
});
