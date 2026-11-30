import { expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { api } from "../api";
import { fixture } from "../test/fixture";
import { Discover } from "./Discover";

vi.mock("../api", () => ({ api: { request: vi.fn() } }));

it("只在已安装来源的发现卡片上显示已添加", async () => {
  const name = "frontend-design";
  const installedRepo = "Anthropics/Skills";
  const otherRepo = "another/skills";
  const snapshot = fixture();
  snapshot.skills.push({
    ...snapshot.skills[0],
    name: "bundle",
    source: {
      kind: "github",
      repo: installedRepo,
      ref: "HEAD",
      path: "tools/bundle-v2",
    },
  });
  vi.mocked(api.request).mockResolvedValue({
    servers: [],
    skills: [
      { source: installedRepo, name, skillId: name },
      { source: otherRepo, name, skillId: name },
      { source: installedRepo, name, skillId: "another-path" },
      { source: otherRepo, name: "new-skill", skillId: "new-skill" },
      { source: installedRepo, name: "bundle", skillId: "bundle" },
    ],
    warnings: [],
    cached: false,
  });
  const onDialog = vi.fn();
  const onOpen = vi.fn();
  const props = { snapshot, onDialog, onOpen, busy: "" };
  const view = render(<Discover {...props} />);
  await userEvent.click(screen.getByRole("tab", { name: "Skills" }));
  const [installed, other, otherPath, fresh, ambiguous] =
    await screen.findAllByRole("article");
  await userEvent.click(
    within(installed).getByRole("button", { name: "已添加" }),
  );
  expect(onOpen).toHaveBeenCalledWith("skills", name);
  expect(within(other).getByText("同名冲突")).toBeVisible();
  expect(within(otherPath).getByText("同名冲突")).toBeVisible();
  expect(within(fresh).getByRole("button", { name: "安装" })).toBeEnabled();
  expect(within(ambiguous).getByText("扫描后确认安装状态")).toBeVisible();
  await userEvent.click(within(other).getByRole("button", { name: "安装" }));
  expect(onDialog).toHaveBeenCalledWith({
    type: "skill-source",
    source: otherRepo,
    preselect: name,
  });
  const alias = {
    ...snapshot.skills[0],
    name: name + "-2",
    sourceName: name,
    source: { kind: "github" as const, repo: otherRepo, ref: "HEAD", path: "" },
  };
  view.rerender(
    <Discover
      {...props}
      snapshot={{ ...snapshot, skills: [...snapshot.skills, alias] }}
    />,
  );
  await userEvent.click(within(other).getByRole("button", { name: "已添加" }));
  expect(onOpen).toHaveBeenLastCalledWith("skills", alias.name);
});
