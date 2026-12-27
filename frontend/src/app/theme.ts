import type { ThemeConfig } from "antd";

export interface PortalThemeInput {
  primaryColor: string;
  headerBg: string;
  siderBg: string;
}

const DEFAULT_THEME: PortalThemeInput = {
  primaryColor: "#1f5eff",
  headerBg: "#0b1b3a",
  siderBg: "#0b1b3a",
};

/**
 * 平台设计令牌统一入口。业务组件不得散落十六进制颜色与字号；
 * 品牌主色、页头与侧边栏背景由租户/区域门户配置注入。
 */
export function buildPortalTheme(input: PortalThemeInput = DEFAULT_THEME): ThemeConfig {
  const primaryColor = safeColor(input.primaryColor, DEFAULT_THEME.primaryColor);
  const headerBg = safeColor(input.headerBg, DEFAULT_THEME.headerBg);
  const siderBg = safeColor(input.siderBg, DEFAULT_THEME.siderBg);
  return {
    token: {
      colorPrimary: primaryColor,
      colorInfo: primaryColor,
      colorSuccess: "#14532d",
      colorSuccessBg: "#ecfdf5",
      colorSuccessBorder: "#86efac",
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
        headerBg,
        siderBg,
        headerHeight: "auto",
        headerPadding: "12px 24px",
      },
      Menu: {
        darkItemBg: siderBg,
        darkSubMenuItemBg: siderBg,
        darkItemSelectedBg: primaryColor,
      },
    },
  };
}

export const portalTheme: ThemeConfig = buildPortalTheme();

function safeColor(value: string | undefined, fallback: string): string {
  return value && /^#[0-9a-fA-F]{6}$/.test(value) ? value : fallback;
}
