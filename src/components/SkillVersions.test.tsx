import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { api } from "../api";
import { fixture } from "../test/fixture";
import { SkillVersions } from "./SkillVersions";

it("来源读取失败时保留当前版本，重试可检测相同版本号的内容变更", async () => {
  const entry = fixture().skills[0];
  entry.source = { kind: "local", dir: "/source" };
  const current = { version: "1.0.0", hash: "installed" };
  const request = vi
    .spyOn(api, "request")
    .mockImplementation(async (_, params) => {
      if (params?.latest) throw new Error("source unavailable");
      return current;
    });
  render(<SkillVersions entry={entry} libraryRoot="/library" />);
  expect(await screen.findByText("1.0.0")).toBeVisible();
  expect(await screen.findByText("读取失败")).toHaveAttribute(
    "title",
    "source unavailable",
  );
  expect(screen.queryByText("可更新")).toBeNull();

  request.mockImplementation(async (_, params) =>
    params?.latest ? { ...current, hash: "changed" } : current,
  );
  await userEvent.click(screen.getByRole("button", { name: "重新检查版本" }));
  expect(await screen.findByText("可更新")).toBeVisible();
  expect(screen.getAllByText("1.0.0")).toHaveLength(2);
});

it("切换到没有来源的 Skill 时忽略上一项迟到的结果，使用短内容指纹", async () => {
  const entry = fixture().skills[0];
  entry.source = { kind: "local", dir: "/source" };
  let finish!: (value: { version: string; hash: string }) => void;
  const pending = new Promise((resolve) => {
    finish = resolve;
  });
  const request = vi
    .spyOn(api, "request")
    .mockImplementation(async (_, params) => {
      if (params?.latest) return pending;
      return { hash: "0123456789abcdef" };
    });
  const view = render(<SkillVersions entry={entry} libraryRoot="/library" />);
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith("skill_version", {
      name: entry.name,
      latest: true,
    }),
  );
  view.rerender(
    <SkillVersions
      entry={{ ...entry, name: "imported", source: null }}
      libraryRoot="/library"
    />,
  );
  expect(await screen.findByText("修订 01234567")).toBeVisible();
  expect(screen.getByText("未记录来源")).toBeVisible();
  await act(async () => finish({ version: "2.0.0", hash: "old-result" }));
  expect(screen.queryByText("可更新")).toBeNull();
  expect(screen.queryByText("2.0.0")).toBeNull();
  expect(request).not.toHaveBeenCalledWith("skill_version", {
    name: "imported",
    latest: true,
  });
});
