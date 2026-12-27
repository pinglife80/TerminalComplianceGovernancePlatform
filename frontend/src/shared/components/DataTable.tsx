import { tr } from "../portal/text";
import { Button, Checkbox, theme } from "antd";
import { useMemo, useState, type CSSProperties, type ReactNode } from "react";

export interface DataTableColumn<T> {
  key: string;
  title: string;
  width?: number;
  render: (record: T) => ReactNode;
  /** 是否允许客户端排序（默认允许；可提供 sortValue 覆盖取值）。 */
  sortable?: boolean;
  sortValue?: (record: T) => string | number;
  /** 关键列默认固定到左侧（横向滚动时保持可见）。 */
  fixed?: boolean;
  defaultHidden?: boolean;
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
  selectable?: boolean;
  selectedKeys?: readonly string[];
  onSelectionChange?: (keys: string[]) => void;
  batchActions?: (selectedKeys: string[], clearSelection: () => void) => ReactNode;
  pageSizeOptions?: readonly number[];
  onPageSizeChange?: (pageSize: number) => void;
  nextCursor?: string | null;
  onCursorNext?: () => void;
  virtual?: boolean;
}

type SortDirection = "ascending" | "descending";

function fallbackSortValue<T>(record: T, column: DataTableColumn<T>): string | number {
  if (column.sortValue) {
    return column.sortValue(record);
  }
  const value = (record as Record<string, unknown>)[column.key];
  if (typeof value === "number" || typeof value === "string") {
    return value;
  }
  return value === null || value === undefined ? "" : String(value);
}

/**
 * 统一数据表格：语义化 table + 服务端分页，支持列显隐/排序、列顺序、固定列、
 * 行选择与批量操作提示、游标分页与可选虚拟滚动（STD-FE-001 §5.3）。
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
  selectable = false,
  selectedKeys,
  onSelectionChange,
  batchActions,
  pageSizeOptions,
  onPageSizeChange,
  nextCursor,
  onCursorNext,
  virtual = false,
}: DataTableProps<T>) {
  const { token } = theme.useToken();
  const [hiddenKeys, setHiddenKeys] = useState<Set<string>>(
    () => new Set(columns.filter((column) => column.defaultHidden).map((column) => column.key)),
  );
  const [order, setOrder] = useState<string[] | null>(null);
  const [sortState, setSortState] = useState<{ key: string; direction: SortDirection } | null>(null);
  const [internalSelected, setInternalSelected] = useState<string[]>([]);
  const [scrollTop, setScrollTop] = useState(0);
  const [columnsPanelOpen, setColumnsPanelOpen] = useState(false);
  const selectionControlled = selectedKeys !== undefined;
  const selected = selectionControlled ? [...selectedKeys] : internalSelected;

  const effectiveOrder = useMemo(() => {
    const keys = columns.map((column) => column.key);
    if (!order) {
      return keys;
    }
    const kept = order.filter((key) => keys.includes(key));
    const added = keys.filter((key) => !kept.includes(key));
    return [...kept, ...added];
  }, [columns, order]);

  const orderedColumns = useMemo(
    () =>
      effectiveOrder
        .map((key) => columns.find((column) => column.key === key))
        .filter((column): column is DataTableColumn<T> => Boolean(column)),
    [columns, effectiveOrder],
  );

  const visibleColumns = orderedColumns.filter((column) => !hiddenKeys.has(column.key));

  const sortedRows = useMemo(() => {
    if (!sortState) {
      return [...rows];
    }
    const column = columns.find((item) => item.key === sortState.key);
    if (!column) {
      return [...rows];
    }
    const direction = sortState.direction === "ascending" ? 1 : -1;
    return [...rows].sort((left, right) => {
      const a = fallbackSortValue(left, column);
      const b = fallbackSortValue(right, column);
      if (typeof a === "number" && typeof b === "number") {
        return (a - b) * direction;
      }
      return String(a).localeCompare(String(b), undefined, { numeric: true }) * direction;
    });
  }, [columns, rows, sortState]);

  const lastPage = Math.max(1, Math.ceil(total / pageSize));
  const startRow = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const endRow = Math.min(page * pageSize, total);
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

  const updateSelection = (next: string[]) => {
    if (!selectionControlled) {
      setInternalSelected(next);
    }
    onSelectionChange?.(next);
  };
  const toggleRow = (key: string, checked: boolean) => {
    updateSelection(
      checked ? [...new Set([...selected, key])] : selected.filter((item) => item !== key),
    );
  };
  const clearSelection = () => updateSelection([]);
  const allVisibleKeys = sortedRows.map((record) => rowKey(record));
  const allSelected =
    allVisibleKeys.length > 0 && allVisibleKeys.every((key) => selected.includes(key));

  const fixedOffsets = new Map<string, number>();
  let fixedLeft = selectable ? 44 : 0;
  for (const column of visibleColumns) {
    if (column.fixed) {
      fixedOffsets.set(column.key, fixedLeft);
      fixedLeft += column.width ?? 140;
    }
  }
  const stickyCell = (column: DataTableColumn<T>, header: boolean): CSSProperties => {
    if (!column.fixed) {
      return {};
    }
    return {
      position: "sticky",
      left: fixedOffsets.get(column.key),
      zIndex: header ? 2 : 1,
      background: header ? token.colorFillAlter : token.colorBgContainer,
    };
  };

  const toggleSort = (column: DataTableColumn<T>) => {
    if (column.sortable === false) {
      return;
    }
    setSortState((previous) => {
      if (!previous || previous.key !== column.key) {
        return { key: column.key, direction: "ascending" };
      }
      return previous.direction === "ascending"
        ? { key: column.key, direction: "descending" }
        : null;
    });
  };

  const moveColumn = (key: string, delta: number) => {
    const index = effectiveOrder.indexOf(key);
    const target = index + delta;
    if (index < 0 || target < 0 || target >= effectiveOrder.length) {
      return;
    }
    const next = [...effectiveOrder];
    [next[index], next[target]] = [next[target], next[index]];
    setOrder(next);
  };

  const toggleHidden = (key: string) => {
    setHiddenKeys((previous) => {
      const next = new Set(previous);
      if (next.has(key)) {
        next.delete(key);
      } else {
        const visibleAfter = orderedColumns.filter(
          (column) => column.key !== key && !next.has(column.key),
        );
        if (visibleAfter.length === 0) {
          return previous;
        }
        next.add(key);
      }
      return next;
    });
  };

  const rowHeight = 44;
  const viewportHeight = 420;
  const useVirtual = virtual && sortedRows.length > 20;
  const virtualStart = useVirtual ? Math.max(0, Math.floor(scrollTop / rowHeight) - 1) : 0;
  const virtualEnd = useVirtual
    ? Math.min(sortedRows.length, virtualStart + Math.ceil(viewportHeight / rowHeight) + 2)
    : sortedRows.length;
  const renderedRows = useVirtual ? sortedRows.slice(virtualStart, virtualEnd) : sortedRows;
  const columnSpan = visibleColumns.length + (selectable ? 1 : 0);

  return (
    <div className="datatable">
      <div className="datatable-toolbar">
        <div className="datatable-columns">
          <button
            type="button"
            className="link-button"
            aria-expanded={columnsPanelOpen}
            onClick={() => setColumnsPanelOpen((open) => !open)}
          >
            {tr("列设置")}
          </button>
          {columnsPanelOpen ? (
            <div className="datatable-columns-panel">
              {orderedColumns.map((column, index) => (
                <div key={column.key} className="datatable-column-item">
                  <Checkbox
                    checked={!hiddenKeys.has(column.key)}
                    onChange={() => toggleHidden(column.key)}
                    aria-label={tr("显示列：__p0__", { p0: column.title })}
                  >
                    {column.title}
                  </Checkbox>
                  <span>
                    <button
                      type="button"
                      className="link-button"
                      aria-label={tr("上移列：__p0__", { p0: column.title })}
                      disabled={index === 0}
                      onClick={() => moveColumn(column.key, -1)}
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      className="link-button"
                      aria-label={tr("下移列：__p0__", { p0: column.title })}
                      disabled={index === orderedColumns.length - 1}
                      onClick={() => moveColumn(column.key, 1)}
                    >
                      ↓
                    </button>
                  </span>
                </div>
              ))}
            </div>
          ) : null}
        </div>
        {sortState ? (
          <span className="datatable-sort-hint">
            {tr("排序：__p0__（__p1__）", {
              p0:
                columns.find((column) => column.key === sortState.key)?.title ??
                sortState.key,
              p1: sortState.direction === "ascending" ? tr("升序") : tr("降序"),
            })}
          </span>
        ) : null}
      </div>
      {selectable && selected.length > 0 ? (
        <div className="datatable-selection-bar" role="status" aria-live="polite">
          <span>{tr("已选择 __p0__ 项；批量操作影响范围以当前筛选结果为准。", { p0: selected.length })}</span>
          {batchActions ? batchActions(selected, clearSelection) : null}
          <Button size="small" onClick={clearSelection}>
            {tr("取消选择")}
          </Button>
        </div>
      ) : null}
      <div
        role="region"
        aria-label={tr("__p0__，可横向滚动", { p0: caption })}
        tabIndex={0}
        onScroll={useVirtual ? (event) => setScrollTop(event.currentTarget.scrollTop) : undefined}
        style={{
          overflowX: "auto",
          overflowY: useVirtual ? "auto" : undefined,
          maxHeight: useVirtual ? viewportHeight + 80 : undefined,
          border: `1px solid ${token.colorBorderSecondary}`,
          borderRadius: token.borderRadius,
        }}
      >
        <table
          style={{
            width: "100%",
            borderCollapse: "collapse",
            fontSize: token.fontSize,
            fontVariantNumeric: "tabular-nums",
          }}
        >
          <caption className="sr-only">{caption}</caption>
          <thead>
            <tr style={{ background: token.colorFillAlter, textAlign: "left" }}>
              {selectable ? (
                <th
                  scope="col"
                  style={{
                    width: 44,
                    padding: "12px 12px",
                    borderBottom: `1px solid ${token.colorBorderSecondary}`,
                  }}
                >
                  <Checkbox
                    checked={allSelected}
                    onChange={(event) => {
                      const next = new Set(selected);
                      for (const key of allVisibleKeys) {
                        if (event.target.checked) {
                          next.add(key);
                        } else {
                          next.delete(key);
                        }
                      }
                      updateSelection([...next]);
                    }}
                    aria-label={tr("选择全部行")}
                  />
                </th>
              ) : null}
              {visibleColumns.map((column) => {
                const ariaSort =
                  sortState?.key === column.key ? sortState.direction : "none";
                return (
                  <th
                    key={column.key}
                    scope="col"
                    aria-sort={column.sortable === false ? undefined : ariaSort}
                    style={{
                      minWidth: column.width,
                      padding: "12px 16px",
                      fontWeight: 600,
                      whiteSpace: "nowrap",
                      borderBottom: `1px solid ${token.colorBorderSecondary}`,
                      ...stickyCell(column, true),
                    }}
                  >
                    {column.sortable === false ? (
                      column.title
                    ) : (
                      <button
                        type="button"
                        className="datatable-sort-button"
                        onClick={() => toggleSort(column)}
                        title={tr("按__p0__排序", { p0: column.title })}
                      >
                        {column.title}
                        {sortState?.key === column.key ? (
                          <span aria-hidden="true">
                            {sortState.direction === "ascending" ? " ▲" : " ▼"}
                          </span>
                        ) : null}
                      </button>
                    )}
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {useVirtual && virtualStart > 0 ? (
              <tr aria-hidden="true">
                <td colSpan={columnSpan} style={{ height: virtualStart * rowHeight }} />
              </tr>
            ) : null}
            {renderedRows.map((record) => {
              const key = rowKey(record);
              return (
                <tr key={key}>
                  {selectable ? (
                    <td style={cellStyle}>
                      <Checkbox
                        checked={selected.includes(key)}
                        onChange={(event) => toggleRow(key, event.target.checked)}
                        aria-label={tr("选择行：__p0__", { p0: key })}
                      />
                    </td>
                  ) : null}
                  {visibleColumns.map((column) => (
                    <td key={column.key} style={{ ...cellStyle, ...stickyCell(column, false) }}>
                      {column.render(record)}
                    </td>
                  ))}
                </tr>
              );
            })}
            {useVirtual && virtualEnd < sortedRows.length ? (
              <tr aria-hidden="true">
                <td
                  colSpan={columnSpan}
                  style={{ height: (sortedRows.length - virtualEnd) * rowHeight }}
                />
              </tr>
            ) : null}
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
          flexWrap: "wrap",
        }}
      >
        <span style={{ color: token.colorTextSecondary }}>
          {tr("第 ")}
          {startRow}-{endRow}
          {tr(" 条 / 共 ")}
          {total}
          {tr(" 条")}
        </span>
        {onPageSizeChange && pageSizeOptions && pageSizeOptions.length > 0 ? (
          <label>
            <span className="sr-only">{tr("每页条数")}</span>
            <select
              name="pageSize"
              aria-label={tr("每页条数")}
              value={pageSize}
              onChange={(event) => onPageSizeChange(Number(event.target.value))}
              style={{
                height: 28,
                padding: "0 6px",
                color: token.colorText,
                background: token.colorBgContainer,
                border: `1px solid ${token.colorBorder}`,
                borderRadius: token.borderRadius,
              }}
            >
              {pageSizeOptions.map((option) => (
                <option key={option} value={option}>
                  {option}
                </option>
              ))}
            </select>
          </label>
        ) : null}
        <button
          type="button"
          disabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
          style={pagerButtonStyle(page <= 1)}
        >
          {tr("上一页")}
        </button>
        <span>
          {page} / {lastPage}
        </span>
        <button
          type="button"
          disabled={page >= lastPage}
          onClick={() => onPageChange(page + 1)}
          style={pagerButtonStyle(page >= lastPage)}
        >
          {tr("下一页")}
        </button>
        {nextCursor && onCursorNext ? (
          <Button size="small" onClick={onCursorNext}>
            {tr("下一页（游标）")}
          </Button>
        ) : null}
      </div>
    </div>
  );
}
