import { useEffect, useRef } from "react";
import { tr } from "../portal/text";

/**
 * 未保存表单离开保护（STD-FE-001 §5.4）：
 * - 拦截刷新/关闭标签页（beforeunload）；
 * - 拦截站内链接跳转（捕获阶段 confirm，确认后放行一次）。
 */
export function useUnsavedChanges(when: boolean, message?: string): void {
  const bypassRef = useRef(false);
  const resolvedMessage =
    message ?? tr("当前表单存在未保存的修改，离开后修改将丢失，确定离开吗？");

  useEffect(() => {
    if (!when) {
      return;
    }
    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = resolvedMessage;
      return resolvedMessage;
    };
    const handleClick = (event: MouseEvent) => {
      if (bypassRef.current || event.defaultPrevented || event.button !== 0) {
        return;
      }
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
        return;
      }
      const target = event.target as Element | null;
      const anchor = target?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!anchor || anchor.target === "_blank" || anchor.hasAttribute("download")) {
        return;
      }
      const url = new URL(anchor.href, window.location.href);
      if (url.origin !== window.location.origin) {
        return;
      }
      if (url.pathname === window.location.pathname && url.search === window.location.search) {
        return;
      }
      if (!window.confirm(resolvedMessage)) {
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      bypassRef.current = true;
      window.setTimeout(() => {
        bypassRef.current = false;
      }, 0);
    };
    window.addEventListener("beforeunload", handleBeforeUnload);
    document.addEventListener("click", handleClick, true);
    return () => {
      window.removeEventListener("beforeunload", handleBeforeUnload);
      document.removeEventListener("click", handleClick, true);
    };
  }, [when, resolvedMessage]);
}
