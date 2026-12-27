/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_AUTH_MODE?: "dev-headers" | "oidc";
  readonly VITE_RUM_ENDPOINT?: string;
  readonly VITE_APP_VERSION?: string;
  readonly VITE_HELP_URL?: string;
  readonly VITE_USER_MANUAL_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
