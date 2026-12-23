/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_AUTH_MODE?: "dev-headers" | "oidc";
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
