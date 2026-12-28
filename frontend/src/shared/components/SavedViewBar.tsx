import { Button, Input, Space, Typography } from "antd";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { tr } from "../portal/text";

interface SavedView {
  name: string;
  query: string;
}

interface SavedViewBarProps {
  pageKey: string;
}

function storageKey(pageKey: string): string {
  return `tcgp.portal.views.${pageKey}`;
}

function readViews(pageKey: string): SavedView[] {
  try {
    const raw = window.localStorage.getItem(storageKey(pageKey));
    if (!raw) {
      return [];
    }
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) {
      return [];
    }
    return parsed.filter(
      (item): item is SavedView =>
        Boolean(item) &&
        typeof item === "object" &&
        typeof (item as SavedView).name === "string" &&
        typeof (item as SavedView).query === "string",
    );
  } catch {
    return [];
  }
}

function writeViews(pageKey: string, views: SavedView[]): void {
  try {
    window.localStorage.setItem(storageKey(pageKey), JSON.stringify(views));
  } catch {
    // 存储不可用时仅影响视图保存，不影响页面查询。
  }
}

/**
 * 保存/应用筛选项视图（STD-FE-001 §5.2/§5.3）。
 * 仅保存非敏感 URL 查询参数；不保存任何 L3 明文或令牌。
 */
export function SavedViewBar({ pageKey }: SavedViewBarProps) {
  const [searchParams, setSearchParams] = useSearchParams();
  const [views, setViews] = useState<SavedView[]>(() => readViews(pageKey));
  const [name, setName] = useState("");
  const [selected, setSelected] = useState("");
  const [detailsOpen, setDetailsOpen] = useState<boolean>(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
      return true;
    }
    return !window.matchMedia("(max-width: 720px)").matches;
  });

  const saveView = () => {
    const trimmed = name.trim();
    if (!trimmed) {
      return;
    }
    const next = [
      ...views.filter((view) => view.name !== trimmed),
      { name: trimmed, query: searchParams.toString() },
    ];
    setViews(next);
    writeViews(pageKey, next);
    setSelected(trimmed);
    setName("");
  };

  const applyView = () => {
    const view = views.find((item) => item.name === selected);
    if (!view) {
      return;
    }
    setSearchParams(new URLSearchParams(view.query), { replace: true });
  };

  const removeView = () => {
    if (!selected) {
      return;
    }
    const next = views.filter((view) => view.name !== selected);
    setViews(next);
    writeViews(pageKey, next);
    setSelected("");
  };

  return (
    <details
      className="saved-view-details"
      open={detailsOpen}
      onToggle={(event) => setDetailsOpen((event.currentTarget as HTMLDetailsElement).open)}
    >
      <summary className="saved-view-toggle">{tr("已保存视图")}</summary>
      <Space wrap size={8} className="saved-view-bar">
        <Typography.Text type="secondary">{tr("已保存视图")}</Typography.Text>
        <select
          aria-label={tr("选择已保存视图")}
          name="savedView"
          value={selected}
          onChange={(event) => setSelected(event.target.value)}
          style={{ height: 32, minWidth: 140 }}
        >
          <option value="">{tr("选择视图")}</option>
          {views.map((view) => (
            <option key={view.name} value={view.name}>
              {view.name}
            </option>
          ))}
        </select>
        <Button disabled={!selected} onClick={applyView}>
          {tr("应用视图")}
        </Button>
        <Button danger disabled={!selected} onClick={removeView}>
          {tr("删除视图")}
        </Button>
        <Input
          name="savedViewName"
          aria-label={tr("视图名称")}
          placeholder={tr("输入视图名称")}
          value={name}
          onChange={(event) => setName(event.target.value)}
          onPressEnter={saveView}
          style={{ width: 150 }}
          maxLength={40}
          autoComplete="off"
        />
        <Button disabled={!name.trim()} onClick={saveView}>
          {tr("保存当前视图")}
        </Button>
      </Space>
    </details>
  );
}
