import { Typography } from "antd";
import { tr } from "../portal/text";

interface AuditHintProps {
  action?: string;
  text?: string;
}

/** 统一的审计提示：告知用户操作将被记录，并提供审计查询入口。 */
export function AuditHint({ action, text }: AuditHintProps) {
  const link = action ? `/audit?action=${encodeURIComponent(action)}` : "/audit";
  return (
    <Typography.Text type="secondary" className="audit-hint">
      {text ?? tr("该操作将写入审计记录（操作人、时间、对象与原因），且不可篡改。")}{" "}
      <a href={link}>{tr("查看审计记录")}</a>
    </Typography.Text>
  );
}
