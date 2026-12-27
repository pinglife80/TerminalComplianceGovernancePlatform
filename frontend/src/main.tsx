import "./index.css";
import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { initRum } from "./shared/observability/rum";

initRum({
  endpoint: import.meta.env.VITE_RUM_ENDPOINT,
  release: import.meta.env.VITE_APP_VERSION ?? "0.10.0",
});

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
