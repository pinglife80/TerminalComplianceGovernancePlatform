import { render } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { AppProviders, AppRoutes } from "../App";
import type { RoleId } from "../shared/portal/catalog";

export function renderPortal(initialEntries: string[], initialRole?: RoleId) {
  return render(
    <AppProviders initialRole={initialRole}>
      <MemoryRouter initialEntries={initialEntries}>
        <AppRoutes />
      </MemoryRouter>
    </AppProviders>,
  );
}
