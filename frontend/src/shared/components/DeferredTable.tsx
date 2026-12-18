import { lazy } from "react";

/**
 * 表格依赖体积较大，按组件级懒加载，避免首屏加载 Table 与 rc-table。
 */
export const DeferredTable = lazy(
  () => import("./LazyTable"),
) as unknown as typeof import("antd").Table;
