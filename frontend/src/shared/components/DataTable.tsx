import { tr } from "../portal/text";
import { theme } from "antd";
import type { CSSProperties, ReactNode } from "react";

export interface DataTableColumn<T> {
  key: string;
  title: string;
  width?: number;
  render: (record: T) => ReactNode;
}

interface DataTableProps<T> {
  caption: string;
  columns: readonly DataTableColumn<T>[];
  rows: readonly T[];
  rowKey: (record: T) => string;
  page: number;
  pageSize: number;
  total: number;
  onPageChange: (page: number) => void;
}

/**
 * 轻量数据表格：使用语义化 table + 设计令牌，避免首屏加载 rc-table。
 * 大结果集仍由服务端分页收敛。
 */
export function DataTable<T>({
  caption,
  columns,
  rows,
  rowKey,
  page,
  pageSize,
  total,
  onPageChange,
}: DataTableProps<T>) {
  const { token } = theme.useToken();
  const lastPage = Math.max(1, Math.ceil(total / pageSize));
  const start = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const end = Math.min(page * pageSize, total);
  const cellStyle: CSSProperties = {
    padding: "12px 16px",
    borderBottom: `1px solid ${token.colorBorderSecondary}`,
    verticalAlign: "top",
  };
  const pagerButtonStyle = (disabled: boolean): CSSProperties => ({
    height: 28,
    padding: "0 10px",
    color: token.colorText,
    background: token.colorBgContainer,
    border: `1px solid ${token.colorBorder}`,
    borderRadius: token.borderRadius,
    cursor: disabled ? "not-allowed" : "pointer",
    opacity: disabled ? 0.5 : 1,
  });

  return (
    <div>
      <div
        role="region"
        aria-label={tr("__p0__，可横向滚动", { p0: caption })}
        tabIndex={0}
        style={{
          overflowX: "auto",
          border: `1px solid ${token.colorBorderSecondary}`,
          borderRadius: token.borderRadius,
        }}
      >
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: token.fontSize }}>
          <caption className="sr-only">{caption}</caption>
          <thead>
            <tr style={{ background: token.colorFillAlter, textAlign: "left" }}>
              {columns.map((column) => (
                <th
                  key={column.key}
                  scope="col"
                  style={{
                    minWidth: column.width,
                    padding: "12px 16px",
                    fontWeight: 600,
                    whiteSpace: "nowrap",
                    borderBottom: `1px solid ${token.colorBorderSecondary}`,
                  }}
                >
                  {column.title}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((record) => (
              <tr key={rowKey(record)}>
                {columns.map((column) => (
                  <td key={column.key} style={cellStyle}>
                    {column.render(record)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div
        style={{
          display: "flex",
          justifyContent: "flex-end",
          alignItems: "center",
          gap: 8,
          padding: "12px 0",
        }}
      >
        <span style={{ color: token.colorTextSecondary }}>
          {tr("第 ")}{start}-{end}{tr(" 条 / 共 ")}{total}{tr(" 条")}</span>
        <button
          type="button"
          disabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
          style={pagerButtonStyle(page <= 1)}
        >
          {tr("上一页")}</button>
        <span>
          {page} / {lastPage}
        </span>
        <button
          type="button"
          disabled={page >= lastPage}
          onClick={() => onPageChange(page + 1)}
          style={pagerButtonStyle(page >= lastPage)}
        >
          {tr("下一页")}</button>
      </div>
    </div>
  );
}
