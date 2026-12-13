import { describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Dialogs } from "./Forms";
import { api } from "../api";
import { fixture, result } from "../test/fixture";
import type { Mutate, ScanResult } from "../types";
vi.mock("../api", () => ({
  api: { request: vi.fn(), pickDirectory: vi.fn() },
  errorMessage: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}));
const scanned: ScanResult = {
  token: "retained-token",
  source: "/sandbox/My Skills",
  skills: [
    {
      name: "new-skill",
      description: "新技能",
      path: "new-skill",
      installed: false,
    },
    {
      name: "existing-skill",
      description: "原有技能",
      path: "existing-skill",
      installed: true,
    },
    {
      name: "existing-skill",
      description: "另一个来源",
      path: "other/existing-skill",
      installed: false,
      nameConflict: true,
    },
  ],
};
const props = () => ({
  snapshot: fixture(),
  mutate: vi.fn<Mutate>().mockResolvedValue(result()),
  busy: "",
  onClose: vi.fn(),
  onDone: vi.fn(),
});
describe("同名资源处理", () => {
  it("添加 Skill 默认保留两份，替换资源库版本时须确认目标 Agent 的冲突", async () => {
    const p = props();
    const entry = p.snapshot.skills[0];
    const conflict = {
      kind: "skills" as const,
      name: entry.name,
      agent: "codex",
      digest: "local",
    };
    vi.mocked(api.request)
      .mockReset()
      .mockResolvedValue({
        ...scanned,
        skills: [{ ...scanned.skills[2], name: entry.name }],
        conflicts: [conflict],
      });
    render(
      <Dialogs
        {...p}
        dialog={{ type: "skill-source", source: scanned.source }}
      />,
    );
    await userEvent.click(screen.getByRole("button", { name: "查找 Skills" }));
    const select = await screen.findByRole("combobox", { name: /的同名处理/ });
    expect(select).toHaveValue("alias");
    const submit = screen.getByRole("button", { name: "安装 1 个 Skill" });
    expect(submit).toBeEnabled();
    await userEvent.selectOptions(select, "replace");
    expect(submit).toBeDisabled();
    await userEvent.click(
      within(screen.getByRole("radiogroup", { name: /Codex/ })).getByRole(
        "radio",
        { name: "删除本机" },
      ),
    );
    expect(p.mutate).not.toHaveBeenCalled();
    await userEvent.click(submit);
    expect(p.mutate).toHaveBeenCalledWith(
      "install_skills",
      expect.objectContaining({
        replacements: [
          { path: scanned.skills[2].path, name: entry.name, hash: entry.hash },
        ],
        resolutions: [{ ...conflict, action: "delete" }],
      }),
      "安装所选 Skills",
    );
  });

  it("选择不同导入来源后必须重新确认其他 Agent 的处理方式", async () => {
    const p = props();
    const conflicts = ["claude", "codex"].map((agent) => ({
      kind: "mcp" as const,
      name: "notes",
      agent,
      digest: agent + "-digest",
    }));
    render(
      <Dialogs
        {...p}
        snapshot={{ ...p.snapshot, conflicts }}
        dialog={{ type: "import", kind: "mcp", name: "notes" }}
      />,
    );
    const source = screen.getByRole("combobox", { name: "导入来源" });
    const confirm = screen.getByRole("button", { name: "确认处理" });
    expect(confirm).toBeDisabled();
    await userEvent.selectOptions(source, "claude-digest");
    await userEvent.click(
      within(screen.getByRole("radiogroup", { name: /Codex/ })).getByRole(
        "radio",
        { name: "删除本机" },
      ),
    );
    expect(confirm).toBeEnabled();
    await userEvent.selectOptions(source, "codex-digest");
    expect(confirm).toBeDisabled();
    await userEvent.click(
      within(screen.getByRole("radiogroup", { name: /Claude Code/ })).getByRole(
        "radio",
        { name: /替换/ },
      ),
    );
    expect(p.mutate).not.toHaveBeenCalled();
    await userEvent.click(confirm);
    expect(p.mutate).toHaveBeenCalledWith(
      "import",
      {
        kind: "mcp",
        name: "notes",
        sourceDigest: "codex-digest",
        resolutions: [{ ...conflicts[0], action: "replace" }],
      },
      expect.any(String),
    );
  });
});

describe("扫描来源的生命周期", () => {
  it("只安装本次扫描中未安装的路径，并在关闭后释放 token", async () => {
    vi.mocked(api.request)
      .mockReset()
      .mockImplementation(
        async <T,>(method: string): Promise<T> =>
          (method === "scan_skills" ? scanned : {}) as T,
      );
    const p = props(),
      view = render(
        <Dialogs
          {...p}
          dialog={{ type: "skill-source", source: "/sandbox/My Skills" }}
        />,
      );
    await userEvent.click(screen.getByRole("button", { name: "查找 Skills" }));
    expect(
      await screen.findByRole("checkbox", { name: /existing-skill.*已安装/ }),
    ).toBeDisabled();
    expect(
      screen.getByRole("checkbox", { name: /existing-skill.*同名冲突/ }),
    ).toBeEnabled();
    await userEvent.click(
      screen.getByRole("button", { name: "安装 2 个 Skill" }),
    );
    expect(p.mutate).toHaveBeenCalledWith(
      "install_skills",
      expect.objectContaining({
        token: "retained-token",
        paths: ["new-skill", "other/existing-skill"],
      }),
      "安装所选 Skills",
    );
    view.unmount();
    await waitFor(() =>
      expect(api.request).toHaveBeenCalledWith("release_scan", {
        token: "retained-token",
      }),
    );
  });
  it("取消仍在下载的扫描后，迟到的结果也会释放", async () => {
    let finish: (scan: ScanResult) => void = () => {};
    vi.mocked(api.request)
      .mockReset()
      .mockImplementation(<T,>(method: string): Promise<T> =>
        method === "scan_skills"
          ? (new Promise<ScanResult>((resolve) => {
              finish = resolve;
            }) as Promise<T>)
          : Promise.resolve({} as T),
      );
    const p = props(),
      view = render(
        <Dialogs
          {...p}
          dialog={{ type: "skill-source", source: "/sandbox/My Skills" }}
        />,
      );
    await userEvent.click(screen.getByRole("button", { name: "查找 Skills" }));
    view.unmount();
    await act(async () => finish(scanned));
    await waitFor(() =>
      expect(api.request).toHaveBeenCalledWith("release_scan", {
        token: "retained-token",
      }),
    );
    expect(p.mutate).not.toHaveBeenCalled();
  });
});
