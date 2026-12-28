import { Alert } from "antd";
import { useState, type ReactNode } from "react";
import { tr } from "../portal/text";

interface InfoNoticeProps {
  title: ReactNode;
  children: ReactNode;
}

/**
 * 页面顶部说明卡片：默认折叠说明正文，保留标题与“展开说明”按钮，
 * 避免长说明在首屏（尤其 200% 缩放与移动端）挤压核心数据。
 */
export function InfoNotice({ title, children }: InfoNoticeProps) {
  const [open, setOpen] = useState(false);
  return (
    <div className={`page-info-notice${open ? " is-open" : ""}`}>
      <Alert
        type="info"
        showIcon
        title={
          <span className="page-info-notice-title">
            <span>{title}</span>
            <button
              type="button"
              className="link-button page-info-notice-toggle"
              aria-expanded={open}
              onClick={() => setOpen((current) => !current)}
            >
              {open ? tr("收起说明") : tr("展开说明")}
            </button>
          </span>
        }
        description={<div className="page-info-notice-body">{children}</div>}
      />
    </div>
  );
}
