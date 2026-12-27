import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DataTable, type DataTableColumn } from "./DataTable";

interface Row {
  id: string;
  name: string;
  count: number;
}

const rows: Row[] = [
  { id: "r1", name: "乙设备", count: 2 },
  { id: "r2", name: "甲设备", count: 10 },
  { id: "r3", name: "丙设备", count: 5 },
];

const columns: DataTableColumn<Row>[] = [
  { key: "name", title: "名称", render: (row) => row.name, fixed: true, width: 120 },
  { key: "count", title: "数量", render: (row) => row.count, sortValue: (row) => row.count },
  { key: "id", title: "标识", render: (row) => row.id, defaultHidden: true },
];

describe("统一数据表格（STD-FE-001 §5.3）", () => {
  it("支持列显隐、列顺序调整与固定列", () => {
    render(
      <DataTable
        caption="测试表格"
        columns={columns}
        rows={rows}
        rowKey={(row) => row.id}
        page={1}
        pageSize={10}
        total={rows.length}
        onPageChange={() => undefined}
      />,
    );
    const table = screen.getByRole("table", { name: "测试表格" });
    expect(within(table).queryByText("标识")).not.toBeInTheDocument();
    expect(within(table).getByText("名称")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "列设置" }));
    const panel = document.querySelector(".datatable-columns-panel") as HTMLElement;
    fireEvent.click(within(panel).getByRole("checkbox", { name: "显示列：标识" }));
    expect(within(table).getByText("标识")).toBeInTheDocument();
    fireEvent.click(within(panel).getByRole("button", { name: "上移列：数量" }));
    const headers = within(table)
      .getAllByRole("columnheader")
      .map((header) => header.textContent?.replace(/[▲▼]/g, "").trim());
    expect(headers).toEqual(["数量", "名称", "标识"]);
  });

  it("支持列排序（升序/降序/取消）并展示排序提示", () => {
    render(
      <DataTable
        caption="排序表格"
        columns={columns}
        rows={rows}
        rowKey={(row) => row.id}
        page={1}
        pageSize={10}
        total={rows.length}
        onPageChange={() => undefined}
      />,
    );
    const table = screen.getByRole("table", { name: "排序表格" });
    const sortButton = screen.getByRole("button", { name: "数量" });
    fireEvent.click(sortButton);
    expect(within(table).getAllByRole("row")[1]).toHaveTextContent("乙设备");
    fireEvent.click(sortButton);
    expect(within(table).getAllByRole("row")[1]).toHaveTextContent("甲设备");
    fireEvent.click(sortButton);
    expect(within(table).getAllByRole("row")[1]).toHaveTextContent("乙设备");
  });

  it("支持行选择、批量操作提示、取消选择与游标分页", () => {
    const onCursorNext = vi.fn();
    const batch = vi.fn();
    render(
      <DataTable
        caption="选择表格"
        columns={columns}
        rows={rows}
        rowKey={(row) => row.id}
        page={1}
        pageSize={2}
        total={5}
        onPageChange={() => undefined}
        selectable
        batchActions={batch}
        nextCursor="cursor-2"
        onCursorNext={onCursorNext}
        pageSizeOptions={[10, 20, 50]}
        onPageSizeChange={() => undefined}
      />,
    );
    fireEvent.click(screen.getByRole("checkbox", { name: "选择行：r2" }));
    expect(screen.getByRole("status")).toHaveTextContent("已选择 1 项");
    expect(screen.getByRole("status")).toHaveTextContent("批量操作影响范围");
    batch.mockReturnValue(<button type="button">批量处理</button>);
    fireEvent.click(screen.getByRole("button", { name: "取消选择" }));
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "下一页（游标）" }));
    expect(onCursorNext).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("combobox", { name: "每页条数" })).toBeInTheDocument();
  });

  it("大数据集启用虚拟滚动时仅渲染可视窗口行", () => {
    const many = Array.from({ length: 40 }, (_, index) => ({
      id: `row-${index}`,
      name: `设备-${index}`,
      count: index,
    }));
    render(
      <DataTable
        caption="虚拟滚动表格"
        columns={columns}
        rows={many}
        rowKey={(row) => row.id}
        page={1}
        pageSize={50}
        total={many.length}
        onPageChange={() => undefined}
        virtual
      />,
    );
    const table = screen.getByRole("table", { name: "虚拟滚动表格" });
    const rendered = within(table).getAllByRole("row").length;
    expect(rendered).toBeLessThan(many.length);
    expect(rendered).toBeGreaterThan(2);
  });
});
