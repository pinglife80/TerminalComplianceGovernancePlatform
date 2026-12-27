import "@testing-library/jest-dom/vitest";
import { configure } from "@testing-library/dom";
import { cleanup } from "@testing-library/react";
import { act } from "react";
import { message } from "antd";
import { afterEach, vi } from "vitest";
import { fetchMock, resetMockBackend } from "./test/mockBackend";

document.documentElement.lang = "zh-CN";
document.title = "终端合规治理平台";

// 认证会话检查与懒加载模块在并行测试负载下需要更宽的等待窗口。
configure({ asyncUtilTimeout: 4000 });

// 单元测试用同步 DOM 节点替代 AntD 静态 message：后者会在组件树外创建独立 React 根并挂自动关闭定时器，
// 在并行测试负载下 jsdom 环境销毁后仍可能触发 Scheduler 回调访问 window（ReferenceError: window is not defined）。
// 同步节点既满足测试对提示文本的查询，又不会留下跨 teardown 的异步任务。
const antdWarnings: string[] = [];
const originalConsoleError = console.error.bind(console);
console.error = (...args: unknown[]) => {
  const text = args.map((item) => (typeof item === "string" ? item : String(item))).join(" ");
  if (text.includes("[antd:")) {
    antdWarnings.push(text);
  }
  originalConsoleError(...args);
};

const messageNodes = new Set<HTMLElement>();

function showTestMessage(content: unknown) {
  const node = document.createElement("div");
  node.className = "ant-message-notice";
  node.setAttribute("role", "status");
  node.textContent = typeof content === "string" || typeof content === "number" ? String(content) : "";
  document.body.appendChild(node);
  messageNodes.add(node);
}

function destroyTestMessages() {
  for (const node of messageNodes) {
    node.remove();
  }
  messageNodes.clear();
}

const testMessage = message as unknown as Record<string, (...args: unknown[]) => void>;
for (const method of ["open", "success", "error", "warning", "info", "loading"]) {
  testMessage[method] = (content: unknown) => {
    showTestMessage(content);
  };
}
testMessage.destroy = destroyTestMessages;

// 清理同步提示节点并卸载组件，等待懒加载路由模块落地，避免测试间相互污染。

afterEach(async () => {
  resetMockBackend();
  try {
    window.localStorage.removeItem("tcgp.portal.locale");
    window.localStorage.removeItem("tcgp.portal.timezone");
  } catch {
    // 忽略禁用存储环境
  }
  destroyTestMessages();
  if (antdWarnings.length > 0) {
    const warnings = [...antdWarnings];
    antdWarnings.length = 0;
    throw new Error(`检测到 AntD 废弃 API/运行期告警（STD-FE-001 §10）：\n${warnings.join("\n")}`);
  }
  cleanup();
  await vi.dynamicImportSettled();
  await act(async () => {
    await new Promise((resolve) => {
      setTimeout(resolve, 15);
    });
  });
});

// Ant Design 组件依赖 matchMedia，jsdom 未实现，需要注入最小桩实现。
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }),
});

if (typeof globalThis.ResizeObserver === "undefined") {
  class ResizeObserverStub {
    observe() {
      return undefined;
    }
    unobserve() {
      return undefined;
    }
    disconnect() {
      return undefined;
    }
  }
  vi.stubGlobal("ResizeObserver", ResizeObserverStub);
}

// 单元测试不启动真实后端，按 BFF 契约返回最小数据集。

vi.stubGlobal("fetch", fetchMock);
