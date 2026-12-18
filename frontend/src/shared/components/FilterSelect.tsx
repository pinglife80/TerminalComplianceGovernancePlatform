import { theme } from "antd";
import type { CSSProperties } from "react";

export interface FilterOption {
  value: string;
  label: string;
}

interface FilterSelectProps {
  ariaLabel: string;
  placeholder: string;
  value?: string;
  options: readonly FilterOption[];
  onChange: (value: string | undefined) => void;
  width?: number;
}

/**
 * 轻量筛选下拉：使用原生 select + 设计令牌，避免把 rc-select 带入首屏。
 */
export function FilterSelect({
  ariaLabel,
  placeholder,
  value,
  options,
  onChange,
  width = 160,
}: FilterSelectProps) {
  const { token } = theme.useToken();
  const style: CSSProperties = {
    height: 32,
    width,
    padding: "0 8px",
    color: token.colorText,
    background: token.colorBgContainer,
    border: `1px solid ${token.colorBorder}`,
    borderRadius: token.borderRadius,
  };

  return (
    <select
      aria-label={ariaLabel}
      value={value ?? ""}
      onChange={(event) => onChange(event.target.value || undefined)}
      style={style}
    >
      <option value="">{placeholder}</option>
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
}
