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

  it("列出所有副本，改选后只需一次确认，取消不写入", async () => {
    const p = props();
    const conflicts = ["claude", "codex", "cursor"].map((agent) => ({
      kind: "mcp" as const,
      name: "notes",
      agent,
      digest: agent + "-digest",
      groupDigest: "group",
      localSummary: "stdio · " + agent + "-runner",
    }));
    const dialog = { type: "import", kind: "mcp", name: "notes" } as const;
    const view = render(
      <Dialogs
        {...p}
        snapshot={{ ...p.snapshot, conflicts }}
        dialog={dialog}
      />,
    );
    const submit = () => screen.getByRole("button", { name: "确认处理" });
    expect(submit()).toBeDisabled();
    expect(screen.getAllByRole("radio")).toHaveLength(3);
    for (const c of conflicts)
      expect(screen.getByText(c.localSummary)).toBeVisible();
    await userEvent.click(screen.getByRole("radio", { name: "Claude Code" }));
    expect(submit()).toBeEnabled();
    await userEvent.click(screen.getByRole("radio", { name: "Codex" }));
    expect(screen.getByText(/删除 Claude Code、Cursor/)).toBeVisible();
    expect(
      screen.getByRole("radio", { name: "Claude Code" }),
    ).not.toBeChecked();
    await userEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(p.onClose).toHaveBeenCalled();
    expect(p.mutate).not.toHaveBeenCalled();

    const changed = conflicts.map((c) => ({ ...c, groupDigest: "changed" }));
    view.rerender(
      <Dialogs
        {...p}
        snapshot={{ ...p.snapshot, conflicts: changed }}
        dialog={dialog}
      />,
    );
    expect(submit()).toBeDisabled();
    expect(screen.getByText(/候选版本或分配已变化/)).toBeVisible();
    await userEvent.click(screen.getByRole("radio", { name: "Codex" }));
    await userEvent.click(submit());
    expect(p.mutate).toHaveBeenCalledExactlyOnceWith(
      "import",
      { kind: "mcp", name: "notes", keep: "codex", groupDigest: "changed" },
      expect.any(String),
    );
  });

  it("列表与单选弹窗展示相同的版本和本组最新标记，不默认选择", () => {
    const p = props();
    const entry = p.snapshot.skills[0];
    p.snapshot.conflicts = [
      {
        kind: "skills",
        name: entry.name,
        agent: "codex",
        digest: "copy",
        groupDigest: "group",
        libraryVersion: "v1.10.0",
        localVersion: "1.9.0",
        latestCandidate: "library",
      },
    ];
    const view = render(<Dialogs {...p} dialog={{ type: "attention" }} />);
    const checkVersions = () => {
      expect(screen.getByText("版本 1.9.0")).toBeVisible();
      expect(screen.getByText("版本 v1.10.0")).toBeVisible();
      expect(
        screen.getByText("本组最新").closest(".conflict-version"),
      ).toHaveTextContent("Siu 资源库");
    };
    checkVersions();
    const dialog = {
      type: "import",
      kind: "skills",
      name: entry.name,
    } as const;
    view.rerender(<Dialogs {...p} dialog={dialog} />);
    checkVersions();
    const library = screen.getByRole("radio", { name: "Siu 资源库" });
    expect(library).toHaveAccessibleDescription(/版本 v1\.10\.0.*本组最新/);
    expect(library).not.toBeChecked();
    expect(screen.getByRole("button", { name: "确认处理" })).toBeDisabled();

    const conflicts = [
      {
        ...p.snapshot.conflicts[0],
        localVersion: undefined,
        latestCandidate: undefined,
      },
    ];
    view.rerender(
      <Dialogs
        {...p}
        snapshot={{ ...p.snapshot, conflicts }}
        dialog={dialog}
      />,
    );
    expect(screen.getByText("版本未知")).toBeVisible();
    expect(screen.queryByText("本组最新")).toBeNull();
  });

  it("刷新后整组冲突消失时不可继续提交或自动转入普通导入", () => {
    const p = props();
    const dialog = {
      type: "import",
      kind: "skills",
      name: p.snapshot.skills[0].name,
    } as const;
    const conflict = {
      kind: dialog.kind,
      name: dialog.name,
      agent: "codex",
      digest: "local",
      groupDigest: "original",
    };
    const view = render(
      <Dialogs
        {...p}
        snapshot={{ ...p.snapshot, conflicts: [conflict] }}
        dialog={dialog}
      />,
    );
    view.rerender(<Dialogs {...p} dialog={dialog} />);
    expect(screen.getByText(/当前没有这组冲突/)).toBeVisible();
    expect(screen.queryByRole("button", { name: "确认处理" })).toBeNull();
    expect(screen.queryByRole("button", { name: "导入管理" })).toBeNull();
  });

  it("已有分配时允许保留资源库，选择本机版本则提示先手动调整", async () => {
    const p = props();
    const onOpen = vi.fn();
    const entry = p.snapshot.mcp[0];
    entry.transport = "http";
    entry.url =
      "https://user:dummy-password@example.com/dummy-path?custom=dummy-query";
    entry.headers = { Authorization: "dummy-header" };
    p.snapshot.conflicts = [
      {
        kind: "mcp",
        name: entry.name,
        agent: "cursor",
        digest: "local",
        groupDigest: "group",
        librarySummary: "HTTP · https://example.com",
      },
    ];
    render(
      <Dialogs
        {...p}
        onOpen={onOpen}
        dialog={{ type: "import", kind: "mcp", name: entry.name }}
      />,
    );
    expect(screen.getByText(/https:\/\/example.com/)).toBeVisible();
    expect(screen.queryByText(/dummy-/)).toBeNull();
    const confirm = screen.getByRole("button", { name: "确认处理" });
    await userEvent.click(screen.getByRole("radio", { name: "Cursor" }));
    expect(confirm).toBeDisabled();
    expect(screen.getByText(/会影响 Claude Code、Codex/)).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "前往调整分配" }));
    expect(onOpen).toHaveBeenCalledWith("mcp", entry.name);
    expect(p.mutate).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("radio", { name: "Siu 资源库" }));
    expect(screen.getByText(/删除 Cursor/)).toBeVisible();
    await userEvent.click(confirm);
    expect(p.mutate).toHaveBeenCalledExactlyOnceWith(
      "import",
      { kind: "mcp", name: entry.name, keep: "library", groupDigest: "group" },
      expect.any(String),
    );
  });

  it("只有一个冲突副本时也能选择它替换未分配的 Skill", async () => {
    const p = props();
    const entry = p.snapshot.skills[0];
    entry.agents = [];
    p.snapshot.conflicts = [
      {
        kind: "skills",
        name: entry.name,
        agent: "codex",
        digest: "local",
        groupDigest: "group",
        localSummary: "新技能",
        librarySummary: "界面设计工作流程 · 1234abcd",
      },
    ];
    render(
      <Dialogs
        {...p}
        dialog={{ type: "import", kind: "skills", name: entry.name }}
      />,
    );
    expect(screen.getByText(/界面设计工作流程/)).toBeVisible();
    await userEvent.click(screen.getByText("新技能"));
    expect(screen.getByText(/用 Codex 的版本替换资源库版本/)).toBeVisible();
    expect(screen.getByText(/通过链接/)).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "确认处理" }));
    expect(p.mutate).toHaveBeenCalledExactlyOnceWith(
      "import",
      { kind: "skills", name: entry.name, keep: "codex", groupDigest: "group" },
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
