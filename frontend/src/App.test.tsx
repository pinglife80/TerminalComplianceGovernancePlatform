import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import App from "./App";

describe("App", () => {
  it("renders the platform title", () => {
    render(<App />);
    expect(screen.getByText("终端合规治理平台")).toBeInTheDocument();
  });

  it("renders module placeholders", () => {
    render(<App />);
    expect(screen.getByText("设备资产")).toBeInTheDocument();
    expect(screen.getByText("审计与报表")).toBeInTheDocument();
  });
});
