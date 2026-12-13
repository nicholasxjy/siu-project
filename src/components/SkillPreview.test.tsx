import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { api } from "../api";
import SkillPreview from "./SkillPreview";

describe("Skill 内容预览", () => {
  it("折叠 YAML 元数据，渲染正文标题、表格、任务和代码", async () => {
    const content = [
      "\uFEFF---",
      "name: review",
      "metadata:",
      "  version: 1.0.0",
      "---",
      "# 发布前检查",
      "",
      "| 参数 | 说明 |",
      "| --- | --- |",
      "| `--all` | 全部 |",
      "",
      "- [x] ~~旧步骤~~",
      "- [ ] 新步骤",
      "",
      "```sh",
      "bun run test",
      "```",
    ].join("\r\n");
    render(<SkillPreview content={content} notify={vi.fn()} />);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "发布前检查",
    );
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    expect(screen.getByRole("columnheader", { name: "参数" })).toBeVisible();
    expect(
      screen.getByRole("cell", { name: "--all" }).querySelector("code"),
    ).toBeVisible();
    const [done, pending] = screen.getAllByRole("checkbox");
    expect(done).toBeChecked();
    expect(pending).not.toBeChecked();
    expect(pending).toBeDisabled();
    expect(screen.getByText("旧步骤").tagName).toBe("DEL");
    expect(screen.getByText("bun run test")).toHaveClass("language-sh");
    const metadata = screen.getByText(/name: review/);
    expect(metadata).not.toBeVisible();
    await userEvent.click(screen.getByText("Skill 元数据"));
    expect(metadata).toBeVisible();
  });

  it("保留正文分隔线和没有闭合的文件头", () => {
    const view = render(
      <SkillPreview content={"---\n\n正文\n\n---\n"} notify={vi.fn()} />,
    );
    expect(screen.getAllByRole("separator")).toHaveLength(2);
    expect(screen.getByText("正文")).toBeVisible();
    view.rerender(
      <SkillPreview content={"---\nname: review\n# 说明"} notify={vi.fn()} />,
    );
    expect(screen.getByText("name: review")).toBeVisible();
    expect(screen.getByRole("heading", { name: "说明" })).toBeVisible();
  });

  it("外部链接经过桌面接口，不加载图片或原始 HTML", async () => {
    const open = vi.spyOn(api, "openURL").mockResolvedValue(undefined);
    render(
      <SkillPreview
        content={
          '[文档](https://example.com/docs)\n\n![图片](https://example.com/image.png)\n\n<iframe src="https://example.com"></iframe>'
        }
        notify={vi.fn()}
      />,
    );
    expect(screen.getByRole("article").querySelector("img, iframe")).toBeNull();
    await userEvent.click(screen.getByRole("link", { name: "文档" }));
    expect(open).toHaveBeenCalledWith("https://example.com/docs");
  });

  it("超出预览上限时提示打开源文件", () => {
    render(
      <SkillPreview content={"a".repeat(60_000) + "末尾"} notify={vi.fn()} />,
    );
    expect(screen.getByRole("article")).not.toHaveTextContent("末尾");
    expect(screen.getByText(/仅预览前 60,000 个字符/)).toBeVisible();
  });
});
