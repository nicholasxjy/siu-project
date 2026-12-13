import { useState } from "react";
import { Icon, ToolIcon } from "../icons";
import type { DialogState, Kind, Snapshot } from "../types";
import { agentLabel } from "../utils";
import { Discover } from "./Discover";
import { Modal, Note } from "./Modal";

interface Props {
  kind: Kind;
  initialTab?: "market" | "manual" | "unmanaged";
  snapshot: Snapshot;
  busy: string;
  onClose: () => void;
  onOpen: (kind: Kind, name: string) => void;
  onSelectDialog: (dialog: DialogState) => void;
}

export function AddResourceDrawer({
  kind,
  initialTab = "market",
  snapshot,
  busy,
  onClose,
  onOpen,
  onSelectDialog,
}: Props) {
  const [tab, setTab] = useState<"market" | "manual" | "unmanaged">(initialTab);
  const unmanaged =
    kind === "mcp"
      ? snapshot.foundMcp.map((m) => ({
          name: m.server.name,
          agents: m.agents,
          conflict: Boolean(
            snapshot.conflicts?.some(
              (c) => c.kind === "mcp" && c.name === m.server.name,
            ),
          ),
        }))
      : snapshot.foundSkills.map((s) => ({
          name: s.name,
          agents: s.at.map((a) => a.agent),
          conflict: Boolean(
            snapshot.conflicts?.some(
              (c) => c.kind === "skills" && c.name === s.name,
            ),
          ),
        }));

  return (
    <Modal
      title={kind === "mcp" ? "添加 MCP 服务" : "添加 Skill"}
      subtitle={
        kind === "mcp"
          ? "从在线市场安装、手动填写连接配置，或导入本机已有条目。"
          : "从 skills.sh 市场发现、扫描 GitHub/本地目录，或导入本机已有 Skill。"
      }
      large
      busy={Boolean(busy)}
      onClose={onClose}
    >
      <div className="segmented add-tabs" role="tablist" aria-label="添加来源">
        <button
          type="button"
          role="tab"
          aria-selected={tab === "market"}
          className={tab === "market" ? "active" : ""}
          onClick={() => setTab("market")}
        >
          在线市场
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "manual"}
          className={tab === "manual" ? "active" : ""}
          onClick={() => setTab("manual")}
        >
          {kind === "mcp" ? "手动配置" : "GitHub / 本地扫描"}
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "unmanaged"}
          className={tab === "unmanaged" ? "active" : ""}
          onClick={() => setTab("unmanaged")}
        >
          本机发现（{unmanaged.length}）
        </button>
      </div>

      {tab === "market" ? (
        <Discover
          snapshot={snapshot}
          initialKind={kind}
          embedded
          busy={busy}
          onOpen={(k, name) => {
            onClose();
            onOpen(k, name);
          }}
          onDialog={(next) => onSelectDialog(next)}
        />
      ) : tab === "manual" ? (
        <div className="add-manual-card">
          <div>
            <strong>
              {kind === "mcp"
                ? "自定义 stdio / HTTP / SSE MCP 服务"
                : "扫描 GitHub 仓库或本地目录中的 SKILL.md"}
            </strong>
            <p
              style={{
                margin: "4px 0 0",
                fontSize: 13,
                color: "var(--secondary)",
              }}
            >
              {kind === "mcp"
                ? "填写命令参数、环境变量或请求头，自动校验各 Agent 协议支持并完成脱敏预览。"
                : "支持 owner/repo、GitHub 子目录链接或本地文件夹，自动检测同名冲突并可选择别名保留或覆盖。"}
            </p>
          </div>
          <div>
            <button
              type="button"
              className="btn primary"
              disabled={Boolean(busy)}
              onClick={() =>
                onSelectDialog({
                  type: kind === "mcp" ? "server" : "skill-source",
                })
              }
            >
              <Icon name="plus" />
              {kind === "mcp" ? "打开配置表单" : "选择来源并扫描"}
            </button>
          </div>
        </div>
      ) : unmanaged.length ? (
        <div className="add-unmanaged-list">
          {unmanaged.map((item) => (
            <div className="add-unmanaged-item" key={item.name}>
              <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
                <ToolIcon name={item.name} kind={kind} />
                <div>
                  <strong style={{ display: "block", fontSize: 13.5 }}>
                    {item.name}
                  </strong>
                  <span style={{ fontSize: 12, color: "var(--secondary)" }}>
                    来自{" "}
                    {item.agents
                      .map((id) => {
                        const ag = snapshot.agents.find((a) => a.id === id);
                        return ag ? agentLabel(ag) : id;
                      })
                      .join("、")}
                  </span>
                </div>
              </div>
              <button
                type="button"
                className="btn small"
                disabled={Boolean(busy)}
                onClick={() =>
                  onSelectDialog({ type: "import", kind, name: item.name })
                }
              >
                <Icon name={item.conflict ? "warning" : "download"} />
                {item.conflict ? "处理冲突" : "导入管理"}
              </button>
            </div>
          ))}
        </div>
      ) : (
        <Note>
          当前未在本机 Agent 中发现未托管的
          {kind === "mcp" ? " MCP 服务" : " Skill"}。
        </Note>
      )}
    </Modal>
  );
}
