import { useCallback, useMemo } from "react";
import { useSearchParams } from "react-router-dom";

export interface UrlQueryState {
  params: URLSearchParams;
  get: (name: string, fallback?: string) => string | undefined;
  getNumber: (name: string, fallback: number) => number;
  set: (name: string, value: string | number | undefined | null, options?: { replace?: boolean }) => void;
  setMany: (
    updates: Record<string, string | number | undefined | null>,
    options?: { replace?: boolean },
  ) => void;
  toggle: (name: string, value: string, options?: { replace?: boolean }) => void;
}

/**
 * 将页面筛选/分页/排序状态同步到 URL（STD-FE-001 §5.3）：
 * 刷新、分享与浏览器返回均可恢复；不写入任何敏感信息。
 */
export function useUrlQueryState(): UrlQueryState {
  const [searchParams, setSearchParams] = useSearchParams();
  const params = useMemo(() => new URLSearchParams(searchParams), [searchParams]);

  const setMany = useCallback(
    (
      updates: Record<string, string | number | undefined | null>,
      options: { replace?: boolean } = {},
    ) => {
      setSearchParams(
        (previous) => {
          const next = new URLSearchParams(previous);
          for (const [key, raw] of Object.entries(updates)) {
            if (raw === undefined || raw === null || raw === "") {
              next.delete(key);
            } else {
              next.set(key, String(raw));
            }
          }
          return next;
        },
        { replace: options.replace ?? true },
      );
    },
    [setSearchParams],
  );

  const get = useCallback(
    (name: string, fallback?: string) => params.get(name) ?? fallback,
    [params],
  );

  const getNumber = useCallback(
    (name: string, fallback: number) => {
      const value = Number(params.get(name));
      return Number.isFinite(value) && value > 0 ? value : fallback;
    },
    [params],
  );

  const set = useCallback(
    (name: string, value: string | number | undefined | null, options?: { replace?: boolean }) => {
      setMany({ [name]: value }, options);
    },
    [setMany],
  );

  const toggle = useCallback(
    (name: string, value: string, options?: { replace?: boolean }) => {
      setMany({ [name]: params.get(name) === value ? undefined : value }, options);
    },
    [params, setMany],
  );

  return { params, get, getNumber, set, setMany, toggle };
}
