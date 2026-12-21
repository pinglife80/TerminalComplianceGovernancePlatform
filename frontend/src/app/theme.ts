import type { ThemeConfig } from "antd";

/**
 * 平台设计令牌统一入口。业务组件不得散落十六进制颜色与字号。
 */
export const portalTheme: ThemeConfig = {
  token: {
    colorPrimary: "#1f5eff",
    colorInfo: "#1f5eff",
    colorSuccess: "#15803d",
    colorWarning: "#b45309",
    colorError: "#b91c1c",
    colorTextSecondary: "#595959",
    colorTextTertiary: "#595959",
    colorTextDescription: "#595959",
    borderRadius: 6,
    fontSize: 14,
  },
  components: {
    Layout: {
      headerBg: "#0b1b3a",
      siderBg: "#0b1b3a",
      headerHeight: "auto",
      headerPadding: "12px 24px",
    },
    Menu: {
      darkItemBg: "#0b1b3a",
      darkSubMenuItemBg: "#0b1b3a",
      darkItemSelectedBg: "#1f5eff",
    },
  },
};
