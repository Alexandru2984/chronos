import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, cleanup } from "@testing-library/react";

afterEach(() => cleanup());
import App from "./App";
import { formatPct } from "./api";

// Mock fetch: /auth/me fails (unauthenticated) so the login page renders.
beforeEach(() => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => ({
      ok: false,
      status: 401,
      text: async () => JSON.stringify({ error: { code: "unauthorized", message: "authentication required" } }),
    })),
  );
});

describe("formatPct", () => {
  it("formats positive and negative percentages", () => {
    expect(formatPct(12.34)).toBe("+12.3%");
    expect(formatPct(-5)).toBe("-5.0%");
    expect(formatPct(0)).toBe("+0.0%");
  });
  it("never produces NaN/Infinity for null (zero denominator)", () => {
    expect(formatPct(null)).toBe("—");
    expect(formatPct(Number.POSITIVE_INFINITY)).toBe("—");
    expect(formatPct(Number.NaN)).toBe("—");
  });
});

describe("App unauthenticated", () => {
  it("renders login form with email and password fields", async () => {
    render(<App />);
    expect(await screen.findByLabelText("Email")).toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Log in" })).toBeInTheDocument();
  });

  it("switches to registration mode", async () => {
    render(<App />);
    const reg = await screen.findByRole("tab", { name: "Register" });
    fireEvent.click(reg);
    await waitFor(() => expect(screen.getByLabelText("Display name")).toBeInTheDocument());
    expect(screen.getByRole("button", { name: "Create account" })).toBeInTheDocument();
  });
});
