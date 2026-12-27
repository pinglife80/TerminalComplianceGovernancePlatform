import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";
import { BrowserRouter, Link, Navigate, Route, Routes, useLocation } from "react-router-dom";
import { PageLoading } from "./shared/components/LoadingState";
import { PageErrorBoundary } from "./shared/components/PageErrorBoundary";
import { trackPageView } from "./shared/observability/rum";
import { PortalAppearanceProvider } from "./shared/portal/AppearanceContext";
import { PortalProvider, usePortal } from "./shared/portal/PortalContext";
import type { RoleId } from "./shared/portal/catalog";
import { tr } from "./shared/portal/text";

const PortalLayout = lazy(() => import("./app/PortalLayout"));
const OverviewPage = lazy(() => import("./features/overview/OverviewPage"));
const DeviceListPage = lazy(() => import("./features/devices/DeviceListPage"));
const ComplianceResultsPage = lazy(() => import("./features/compliance/ComplianceResultsPage"));
const ActionStatusPage = lazy(() => import("./features/actions/ActionStatusPage"));
const AlertsPage = lazy(() => import("./features/alerts/AlertsPage"));
const AuditQueryPage = lazy(() => import("./features/audit/AuditQueryPage"));
const RulesPage = lazy(() => import("./features/rules/RulesPage"));
const PoliciesPage = lazy(() => import("./features/policies/PoliciesPage"));
const ConfigsPage = lazy(() => import("./features/configs/ConfigsPage"));
const ListsPage = lazy(() => import("./features/lists/ListsPage"));
const FederationPage = lazy(() => import("./features/federation/FederationPage"));
const AutonomyPage = lazy(() => import("./features/autonomy/AutonomyPage"));
const ReportsPage = lazy(() => import("./features/reports/ReportsPage"));
const ModelsPage = lazy(() => import("./features/models/ModelsPage"));
const AccessPage = lazy(() => import("./features/access/AccessPage"));
const SettingsPage = lazy(() => import("./features/settings/SettingsPage"));
const DatasourcesPage = lazy(() => import("./features/datasources/DatasourcesPage"));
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
      <PortalProvider initialRole={initialRole}>
        <PortalAppearanceProvider>{children}</PortalAppearanceProvider>
      </PortalProvider>
    </QueryClientProvider>
  );
}

function LazyPage({ children }: { children: ReactNode }) {
  const location = useLocation();
  return (
    <PageErrorBoundary resetKey={location.pathname}>
      <Suspense fallback={<PageLoading label={tr("正在加载页面模块…")} />}>{children}</Suspense>
    </PageErrorBoundary>
  );
}

export function AppRoutes() {
  const { authStatus } = usePortal();
  const location = useLocation();
  useEffect(() => {
    trackPageView(location.pathname);
  }, [location.pathname]);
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
      <Route element={<LazyPage><PortalLayout /></LazyPage>}>
        <Route index element={<Navigate to="/devices" replace />} />
        <Route path="/login" element={<Navigate to="/devices" replace />} />
        <Route
          path="/overview"
          element={
            <LazyPage>
              <OverviewPage />
            </LazyPage>
          }
        />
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
          path="/policies"
          element={
            <LazyPage>
              <PoliciesPage />
            </LazyPage>
          }
        />
        <Route
          path="/configs"
          element={
            <LazyPage>
              <ConfigsPage />
            </LazyPage>
          }
        />
        <Route
          path="/lists"
          element={
            <LazyPage>
              <ListsPage />
            </LazyPage>
          }
        />
        <Route
          path="/federation"
          element={
            <LazyPage>
              <FederationPage />
            </LazyPage>
          }
        />
        <Route
          path="/autonomy"
          element={
            <LazyPage>
              <AutonomyPage />
            </LazyPage>
          }
        />
        <Route
          path="/reports"
          element={
            <LazyPage>
              <ReportsPage />
            </LazyPage>
          }
        />
        <Route
          path="/models"
          element={
            <LazyPage>
              <ModelsPage />
            </LazyPage>
          }
        />
        <Route
          path="/access"
          element={
            <LazyPage>
              <AccessPage />
            </LazyPage>
          }
        />
        <Route
          path="/datasources"
          element={
            <LazyPage>
              <DatasourcesPage />
            </LazyPage>
          }
        />
        <Route
          path="/settings"
          element={
            <LazyPage>
              <SettingsPage />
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
              <h2>{tr("页面不存在")}</h2>
              <p>{tr("请从左侧主导航选择页面。")}</p>
              <Link to="/devices">{tr("返回设备资产")}</Link>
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
