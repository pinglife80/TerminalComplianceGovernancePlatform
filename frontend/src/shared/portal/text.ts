import type { PortalLocale } from "./i18n";
import { EN_TEXT } from "./messages-en";

let activeLocale: PortalLocale = "zh-CN";

export function setActiveLocale(locale: PortalLocale): void {
  activeLocale = locale;
}

export function getActiveLocale(): PortalLocale {
  return activeLocale;
}

const PLACEHOLDER = /__p(\d+)__/g;

function translateCore(core: string): string {
  if (activeLocale !== "en-US") {
    return core;
  }
  return EN_TEXT[core] ?? core;
}

/**
 * 业务明细文案翻译入口：以中文源文案为 key 查询英文词典，
 * 支持 __p0__ 形式占位符插值并保留首尾空白（适配 JSX 文本节点）。
 */
export function tr(source: string, values?: Record<string, string | number>): string {
  const match = source.match(/^(\s*)([\s\S]*?)(\s*)$/);
  const lead = match?.[1] ?? "";
  const trail = match?.[3] ?? "";
  const core = match?.[2] ?? source;
  let text = translateCore(core);
  if (values && text.includes("__p")) {
    text = text.replace(PLACEHOLDER, (placeholder, rawIndex: string) => {
      const key = `p${rawIndex}`;
      const value = values[key];
      return value === undefined ? placeholder : String(value);
    });
  }
  return `${lead}${text}${trail}`;
}

const localizedCache = new WeakMap<object, object>();

/**
 * 对模块级常量（标签映射、筛选项）提供按当前 locale 动态翻译的只读代理，
 * 避免模块初始化时固化中文文案。
 */
export function localized<T>(value: T): T {
  if (typeof value === "string") {
    return tr(value) as unknown as T;
  }
  if (!value || typeof value !== "object") {
    return value;
  }
  const target = value as object;
  const cached = localizedCache.get(target);
  if (cached) {
    return cached as T;
  }
  const proxy = new Proxy(target, {
    get(object, property, receiver) {
      const result = Reflect.get(object, property, receiver);
      if (typeof property === "symbol") {
        return result;
      }
      if (typeof result === "string") {
        return tr(result);
      }
      if (result && typeof result === "object") {
        return localized(result);
      }
      return result;
    },
    getOwnPropertyDescriptor(object, property) {
      const descriptor = Reflect.getOwnPropertyDescriptor(object, property);
      if (descriptor && "value" in descriptor && typeof descriptor.value === "string") {
        return { ...descriptor, value: tr(descriptor.value) };
      }
      return descriptor;
    },
  });
  localizedCache.set(target, proxy);
  return proxy as T;
}
