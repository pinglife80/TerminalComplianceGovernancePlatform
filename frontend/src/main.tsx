import "@ant-design/v5-patch-for-react-19";
import "./index.css";
import React from "react";
import ReactDOM from "react-dom/client";
import { ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";
import App from "./App";
import { portalTheme } from "./app/theme";

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <ConfigProvider locale={zhCN} theme={portalTheme}>
      <App />
    </ConfigProvider>
  </React.StrictMode>,
);
