/** 轻量加载占位（无 AntD 依赖），用于 Suspense 首屏与懒加载边界。 */
export function PageLoading({ label }: { label: string }) {
  return (
    <div role="status" aria-live="polite" className="page-loading">
      <span>{label}</span>
      <div className="page-loading-skeleton" aria-hidden="true">
        <span />
        <span />
        <span />
        <span />
      </div>
    </div>
  );
}
