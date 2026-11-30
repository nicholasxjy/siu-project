import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { fixture, result } from "../test/fixture";
import type { Kind, RunSkillBatch } from "../types";
import { Library } from "./Library";

function renderLibrary(kind: Kind = "skills") {
  const snapshot = fixture();
  const design = snapshot.skills[0];
  snapshot.skills.push(
    { ...design, name: "code-review" },
    {
      ...design,
      name: "release-notes",
      enabled: false,
      agents: ["claude", "codex"],
      states: { claude: "paused", codex: "paused", cursor: "off" },
      source: {
        kind: "github",
        repo: "example/workflows",
        ref: "HEAD",
        path: "release-notes",
      },
    },
  );
  const onSelect = vi.fn();
  const onAllocation = vi.fn();
  const onDialog = vi.fn();
  const onPause = vi.fn();
  const onBatch = vi.fn<RunSkillBatch>(async (_action, names) => ({
    ...result(snapshot),
    items: names.map((name) => ({ name, status: "done", message: "已完成" })),
  }));
  render(
    <Library
      snapshot={snapshot}
      kind={kind}
      agentFilter=""
      onClearAgent={vi.fn()}
      selected={kind === "mcp" ? "context7" : design.name}
      onSelect={onSelect}
      onDialog={onDialog}
      onDiscover={vi.fn()}
      onAllocation={onAllocation}
      onPause={onPause}
      onBatch={onBatch}
      busy=""
      notify={vi.fn()}
    />,
  );
  return {
    user: userEvent.setup(),
    snapshot,
    onBatch,
    onSelect,
    onAllocation,
    onDialog,
    onPause,
  };
}

const row = (name: string) =>
  screen.getByRole("checkbox", { name: `选择 ${name}` });
const header = () => screen.getByRole("checkbox", { name: "全选筛选结果" });
const batchAction = (name: string) =>
  within(screen.getByRole("group", { name: "批量操作" })).getByRole("button", {
    name,
  });

describe("Skills 批量操作", () => {
  it("勾选资源时保留当前详情和 Agent 配置，清除选择后取消勾选", async () => {
    const { user, onSelect, onAllocation, onDialog, onPause, onBatch } =
      renderLibrary();
    await user.click(row("code-review"));

    expect(row("code-review")).toBeChecked();
    expect(
      within(screen.getByRole("complementary", { name: "资源详情" })).getByRole(
        "heading",
        { name: "frontend-design" },
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onSelect).not.toHaveBeenCalled();
    expect(onAllocation).not.toHaveBeenCalled();
    expect(onDialog).not.toHaveBeenCalled();
    expect(onPause).not.toHaveBeenCalled();
    expect(onBatch).not.toHaveBeenCalled();

    await user.click(batchAction("清除选择"));
    expect(row("code-review")).not.toBeChecked();
  });

  it("来源和表头显示半选，折叠后仍计入筛选结果", async () => {
    const { user } = renderLibrary();
    const group = () =>
      screen.getByRole("checkbox", { name: "选择来源 anthropics/skills" });
    const collapse = () =>
      screen.getByRole("button", { name: /anthropics\/skills/ });
    await user.click(row("frontend-design"));
    expect(group()).toBePartiallyChecked();
    expect(header()).toBePartiallyChecked();

    await user.click(collapse());
    expect(
      screen.queryByRole("checkbox", { name: "选择 frontend-design" }),
    ).not.toBeInTheDocument();
    expect(group()).toBePartiallyChecked();
    expect(header()).toBePartiallyChecked();

    await user.click(group());
    expect(group()).toBeChecked();
    expect(header()).toBePartiallyChecked();
    expect(row("release-notes")).not.toBeChecked();
    await user.click(header());
    expect(header()).toBeChecked();
    expect(row("release-notes")).toBeChecked();

    await user.click(collapse());
    expect(row("frontend-design")).toBeChecked();
    expect(row("code-review")).toBeChecked();
  });

  it("筛掉资源时清除其选择，清空搜索后也不会恢复", async () => {
    const { user, onBatch } = renderLibrary();
    const search = screen.getByRole("textbox", { name: "搜索 Skills" });
    await user.click(row("frontend-design"));
    await user.click(row("code-review"));
    await user.type(search, "code-review");
    await waitFor(() => expect(header()).toBeChecked());
    await user.clear(search);
    expect(
      await screen.findByRole("checkbox", { name: "选择 frontend-design" }),
    ).not.toBeChecked();
    expect(row("code-review")).toBeChecked();

    await user.click(batchAction("暂停"));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onBatch).toHaveBeenCalledExactlyOnceWith(
      "pause",
      ["code-review"],
      undefined,
    );
  });

  it.each([
    { button: "恢复", action: "resume", name: "release-notes" },
    { button: "更新", action: "update", name: "frontend-design" },
  ])("直接$button所选资源", async ({ button, action, name }) => {
    const { user, onBatch } = renderLibrary();
    await user.click(row(name));
    await user.click(batchAction(button));

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onBatch).toHaveBeenCalledExactlyOnceWith(action, [name], undefined);
  });

  it.each([
    {
      button: "分配给 Agent",
      action: "assign",
      name: "frontend-design",
      agents: ["Codex", "Cursor"],
      ids: ["codex", "cursor"],
    },
    {
      button: "取消分配",
      action: "unassign",
      name: "release-notes",
      agents: ["Claude Code", "Codex"],
      ids: ["claude", "codex"],
    },
  ])(
    "确认$button后提交选中的资源和多个 Agent",
    async ({ button, action, name, agents, ids }) => {
      const { user, onBatch } = renderLibrary();
      await user.click(row(name));
      await user.click(batchAction(button));
      const dialog = within(screen.getByRole("dialog"));
      const confirm = dialog.getByRole("button", { name: `确认${button}` });
      expect(confirm).toBeDisabled();
      for (const agent of agents) {
        await user.click(
          dialog.getByRole("checkbox", { name: new RegExp(`^${agent}`) }),
        );
      }
      expect(onBatch).not.toHaveBeenCalled();
      await user.click(confirm);

      expect(onBatch).toHaveBeenCalledExactlyOnceWith(action, [name], ids);
    },
  );

  it("删除确认列出所选资源，仅确认后执行删除", async () => {
    const { user, onBatch } = renderLibrary();
    await user.click(row("frontend-design"));
    await user.click(row("code-review"));
    await user.click(batchAction("删除"));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("frontend-design");
    expect(dialog).toHaveTextContent("code-review");
    expect(dialog).not.toHaveTextContent("release-notes");
    await user.click(within(dialog).getByRole("button", { name: "取消" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onBatch).not.toHaveBeenCalled();

    await user.click(batchAction("删除"));
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "确认删除",
      }),
    );
    expect(onBatch).toHaveBeenCalledOnce();
    const [action, names] = onBatch.mock.calls[0];
    expect(action).toBe("delete");
    expect([...names].sort()).toEqual(["code-review", "frontend-design"]);
  });

  it("批量结果返回后仅保留失败的资源选择", async () => {
    const { user, snapshot, onBatch } = renderLibrary();
    onBatch.mockResolvedValueOnce({
      ...result(snapshot),
      items: [
        { name: "frontend-design", status: "done", message: "已暂停" },
        { name: "code-review", status: "failed", message: "写入失败" },
        { name: "release-notes", status: "skipped", message: "已暂停" },
      ],
    });
    await user.click(header());
    await user.click(batchAction("暂停"));

    await waitFor(() => expect(row("frontend-design")).not.toBeChecked());
    expect(row("release-notes")).not.toBeChecked();
    expect(row("code-review")).toBeChecked();
    expect(header()).toBePartiallyChecked();
  });

  it("MCP 保留单项选择和 Agent 配置操作", async () => {
    const { user, onBatch, onSelect, onAllocation } = renderLibrary("mcp");
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("group", { name: "批量操作" }),
    ).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "查看 Context7 详情" }),
    );
    expect(onSelect).toHaveBeenCalledWith("context7");
    await user.click(
      within(screen.getByRole("table")).getByRole("button", {
        name: "Context7 · Codex · 已配置",
      }),
    );
    expect(onAllocation).toHaveBeenCalledWith(
      expect.objectContaining({ name: "context7" }),
      expect.objectContaining({ id: "codex" }),
    );
    expect(onBatch).not.toHaveBeenCalled();
  });
});
