import { Typography, theme } from "antd";
import { tr } from "../portal/text";

export interface DiffViewProps {
  before: Record<string, unknown> | string | null | undefined;
  after: Record<string, unknown> | string | null | undefined;
  title?: string;
}

function asText(value: unknown): string {
  if (value === null || value === undefined) {
    return "—";
  }
  if (typeof value === "string") {
    return value;
  }
  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return String(value);
  }
}

function entriesOf(value: Record<string, unknown> | string | null | undefined): Record<string, unknown> {
  if (!value) {
    return {};
  }
  if (typeof value === "string") {
    return { value };
  }
  return value;
}

/**
 * 变更前后差异视图（STD-FE-001 §5.4）：仅展示发生变化的字段，长文本保留换行。
 */
export function DiffView({ before, after, title }: DiffViewProps) {
  const { token } = theme.useToken();
  const beforeMap = entriesOf(before);
  const afterMap = entriesOf(after);
  const keys = [...new Set([...Object.keys(beforeMap), ...Object.keys(afterMap)])];
  const changed = keys.filter(
    (key) => JSON.stringify(beforeMap[key]) !== JSON.stringify(afterMap[key]),
  );
  return (
    <div className="diff-view">
      {title ? <Typography.Text strong>{title}</Typography.Text> : null}
      {changed.length === 0 ? (
        <Typography.Text type="secondary">{tr("变更前后无差异")}</Typography.Text>
      ) : (
        <div
          role="table"
          aria-label={title ?? tr("变更前后差异")}
          style={{
            display: "grid",
            gridTemplateColumns: "minmax(120px, 1fr) minmax(0, 2fr) minmax(0, 2fr)",
            gap: 8,
            fontSize: token.fontSize,
          }}
        >
          <span role="columnheader">{tr("字段")}</span>
          <span role="columnheader">{tr("变更前")}</span>
          <span role="columnheader">{tr("变更后")}</span>
          {changed.map((key) => (
            <div key={key} role="row" style={{ display: "contents" }}>
              <Typography.Text code role="cell">
                {key}
              </Typography.Text>
              <pre role="cell" style={{ margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-word" }}>
                {asText(beforeMap[key])}
              </pre>
              <pre role="cell" style={{ margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-word" }}>
                {asText(afterMap[key])}
              </pre>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
