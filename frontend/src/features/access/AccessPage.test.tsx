import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderPortal } from "../../test/renderPortal";

describe("用户与权限管理页", () => {
  it("管理员只读查看角色矩阵、权限点与 OIDC 组映射", async () => {
    renderPortal(["/access"], "admin");

    expect(
      await screen.findByRole("heading", { level: 2, name: /用户与权限管理/ }),
    ).toBeInTheDocument();
    const matrix = await screen.findByRole("table", { name: "角色权限矩阵" });
    expect(within(matrix).getByText("中心管理员")).toBeInTheDocument();
    expect(within(matrix).getAllByText("VIEWER").length).toBeGreaterThan(0);
    expect(within(matrix).getAllByText("access:read").length).toBeGreaterThan(0);

    const mappings = screen.getByRole("table", { name: "OIDC 组映射" });
    expect(within(mappings).getByText("tcgp-security-admin")).toBeInTheDocument();
    expect(within(mappings).getByText(/ADMIN 组必须独占/)).toBeInTheDocument();
    expect(screen.getByText("IdP 组映射模式（只读）")).toBeInTheDocument();
    expect(screen.getByText("当前身份与数据范围")).toBeInTheDocument();
  });

  it("非管理员无权限访问且不展示权限矩阵数据", async () => {
    renderPortal(["/access"], "observer");

    expect(
      await screen.findByRole("heading", { level: 2, name: /用户与权限管理/ }),
    ).toBeInTheDocument();
    expect(await screen.findByText("无权限访问用户与权限管理")).toBeInTheDocument();
    expect(screen.queryByRole("table", { name: "角色权限矩阵" })).not.toBeInTheDocument();
    expect(screen.queryByText("tcgp-security-admin")).not.toBeInTheDocument();
  });
});
