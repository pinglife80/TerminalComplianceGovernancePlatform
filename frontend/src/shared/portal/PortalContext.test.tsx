import { render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { AppProviders } from "../../App";
import { REGIONS, TENANTS } from "./catalog";
import { usePortal } from "./PortalContext";

function ScopeProbe() {
  const { authStatus, can, tenant, region } = usePortal();
  const permission = "device:sensitive:read";
  return (
    <div>
      <span data-testid="status">{authStatus}</span>
      <span data-testid="same-tenant">
        {String(can(permission, { tenantId: tenant.id, regionId: region.id }))}
      </span>
      <span data-testid="other-tenant">
        {String(can(permission, { tenantId: TENANTS[1].id }))}
      </span>
      <span data-testid="other-region">
        {String(can(permission, { regionId: REGIONS[1].id }))}
      </span>
      <span data-testid="no-scope">{String(can(permission))}</span>
    </div>
  );
}

describe("前端权限 can(permission, scope) 语义（STD-FE-001 §6）", () => {
  it("支持可选 scope 并拒绝跨租户/跨区域 UI 误用", async () => {
    render(
      <AppProviders initialRole="operator">
        <ScopeProbe />
      </AppProviders>,
    );
    await waitFor(() =>
      expect(["dev-headers", "authenticated"]).toContain(screen.getByTestId("status").textContent),
    );
    await waitFor(() => expect(screen.getByTestId("no-scope").textContent).toBe("true"));
    expect(screen.getByTestId("same-tenant").textContent).toBe("true");
    expect(screen.getByTestId("other-tenant").textContent).toBe("false");
    expect(screen.getByTestId("other-region").textContent).toBe("false");
  });
});
