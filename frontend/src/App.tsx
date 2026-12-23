import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { lazy, Suspense, useState, type ReactNode } from "react";
import { BrowserRouter, Link, Navigate, Route, Routes } from "react-router-dom";
import PortalLayout from "./app/PortalLayout";
import { PageLoading } from "./shared/components/AsyncStates";
import { PortalProvider, usePortal } from "./shared/portal/PortalContext";
import type { RoleId } from "./shared/portal/catalog";

const DeviceListPage = lazy(() => import("./features/devices/DeviceListPage"));
const ComplianceResultsPage = lazy(() => import("./features/compliance/ComplianceResultsPage"));
const ActionStatusPage = lazy(() => import("./features/actions/ActionStatusPage"));
const AlertsPage = lazy(() => import("./features/alerts/AlertsPage"));
const AuditQueryPage = lazy(() => import("./features/audit/AuditQueryPage"));
const RulesPage = lazy(() => import("./features/rules/RulesPage"));
const RuntimePage = lazy(() => import("./features/operations/RuntimePage"));
const LoginPage = lazy(() => import("./features/auth/LoginPage"));

interface AppProvidersProps {
  children: ReactNode;
  initialRole?: RoleId;
}

export function AppProviders({ children, initialRole }: AppProvidersProps) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            retry: false,
            refetchOnWindowFocus: false,
            staleTime: 30_000,
          },
        },
      }),
  );

  return (
    <QueryClientProvider client={queryClient}>
      <PortalProvider initialRole={initialRole}>{children}</PortalProvider>
    </QueryClientProvider>
  );
}

function LazyPage({ children }: { children: ReactNode }) {
  return <Suspense fallback={<PageLoading label="正在加载页面模块…" />}>{children}</Suspense>;
}

export function AppRoutes() {
  const { authStatus } = usePortal();
  const authenticated = authStatus === "authenticated" || authStatus === "dev-headers";

  if (!authenticated) {
    return (
      <LazyPage>
        <LoginPage />
      </LazyPage>
    );
  }

  return (
    <Routes>
      <Route element={<PortalLayout />}>
        <Route index element={<Navigate to="/devices" replace />} />
        <Route path="/login" element={<Navigate to="/devices" replace />} />
        <Route
          path="/devices"
          element={
            <LazyPage>
              <DeviceListPage />
            </LazyPage>
          }
        />
        <Route
          path="/compliance-results"
          element={
            <LazyPage>
              <ComplianceResultsPage />
            </LazyPage>
          }
        />
        <Route
          path="/actions"
          element={
            <LazyPage>
              <ActionStatusPage />
            </LazyPage>
          }
        />
        <Route
          path="/alerts"
          element={
            <LazyPage>
              <AlertsPage />
            </LazyPage>
          }
        />
        <Route
          path="/audit"
          element={
            <LazyPage>
              <AuditQueryPage />
            </LazyPage>
          }
        />
        <Route
          path="/rules"
          element={
            <LazyPage>
              <RulesPage />
            </LazyPage>
          }
        />
        <Route
          path="/runtime"
          element={
            <LazyPage>
              <RuntimePage />
            </LazyPage>
          }
        />
        <Route
          path="*"
          element={
            <div>
              <h2>页面不存在</h2>
              <p>请从左侧主导航选择页面。</p>
              <Link to="/devices">返回设备资产</Link>
            </div>
          }
        />
      </Route>
    </Routes>
  );
}

export default function App() {
  return (
    <AppProviders>
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </AppProviders>
  );
}
