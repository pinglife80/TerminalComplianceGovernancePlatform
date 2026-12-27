import { App, Input, Space, Tag, Typography } from "antd";
import { tr } from "../portal/text";
import { AuditHint } from "./AuditHint";

type ModalHook = ReturnType<typeof App.useApp>["modal"];

export interface DangerConfirmOptions {
  title: string;
  impact: string;
  irreversible?: boolean;
  auditAction?: string;
  okText: string;
  reasonRequired?: boolean;
  onConfirm: (reason: string) => void | Promise<unknown>;
}

/**
 * 统一危险操作二次确认（STD-FE-001 §5.4–§5.6）：
 * 展示影响范围、不可逆提示与审计提示；按需要求填写原因。
 */
export function confirmDanger(modal: ModalHook, options: DangerConfirmOptions): void {
  const state = { reason: "", error: "" };
  modal.confirm({
    title: options.title,
    width: 520,
    okText: options.okText,
    okButtonProps: { danger: true },
    cancelText: tr("取消"),
    content: (
      <Space orientation="vertical" size={8} style={{ width: "100%" }}>
        <Typography.Text>{options.impact}</Typography.Text>
        {options.irreversible ? <Tag color="red">{tr("不可逆操作")}</Tag> : null}
        <AuditHint action={options.auditAction} />
        {options.reasonRequired ? (
          <label style={{ display: "block" }}>
            <span>{tr("操作原因（必填）")}</span>
            <Input.TextArea
              name="dangerConfirmReason"
              aria-label={tr("操作原因")}
              rows={2}
              maxLength={500}
              autoComplete="off"
              spellCheck={false}
              onChange={(event) => {
                state.reason = event.target.value;
              }}
              placeholder={tr("说明本次操作原因，原因将写入审计记录")}
            />
          </label>
        ) : null}
      </Space>
    ),
    onOk: async () => {
      const reason = state.reason.trim();
      if (options.reasonRequired && !reason) {
        throw new Error(tr("请填写操作原因"));
      }
      await options.onConfirm(reason);
    },
  });
}
