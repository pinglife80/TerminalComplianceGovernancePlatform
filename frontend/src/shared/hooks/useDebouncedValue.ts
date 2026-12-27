import { useEffect, useState } from "react";

/** 对筛选输入做防抖，避免每次按键都触发 BFF 查询（STD-FE-001 §8）。 */
export function useDebouncedValue<T>(value: T, delayMs = 250): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs);
    return () => window.clearTimeout(timer);
  }, [value, delayMs]);
  return debounced;
}
