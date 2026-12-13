import { api, errorMessage } from "../api";
import { Avatar, Icon, ToolIcon } from "../icons";
import type {
  DialogState,
  Diagnostic,
  Kind,
  ResourceConflict,
  Snapshot,
} from "../types";
import {
  agentLabel,
  displayName,
  shortPath,
  summarizeResource,
} from "../utils";
import { Modal, Note } from "./Modal";

interface Props {
  snapshot: Snapshot;
  issues?: string[];
  busy: string;
  onClose: () => void;
  onSync: () => void;
  onDialog: (dialog: DialogState) => void;
  notify: (message: string) => void;
}

export function AttentionDrawer({
  snapshot,
  issues = [],
  busy,
  onClose,
  onSync,
  onDialog,
  notify,
}: Props) {
  const baseDiagnostics: Diagnostic[] = snapshot.diagnostics?.length
    ? snapshot.diagnostics
    : snapshot.issues.map((message) => ({
        kind: "agent" as const,
        code: "issue",
        message,
      }));
  const extraIssues = issues
    .filter(
      (msg) =>
        !snapshot.issues.includes(msg) &&
        !baseDiagnostics.some((d) => d.message === msg),
    )
    .map((message) => ({
      kind: "agent" as const,
      code: "issue",
      message,
    }));
  const diagnostics: Diagnostic[] = [...baseDiagnostics, ...extraIssues];

  const conflicts = snapshot.conflicts ?? [];
  const conflictGroups = new Map<string, ResourceConflict[]>();
  for (const c of conflicts) {
    const key = `${c.kind}:${c.name}`;
    const list = conflictGroups.get(key);
    if (list) list.push(c);
    else conflictGroups.set(key, [c]);
  }

  const unmanagedMcp = snapshot.foundMcp.filter(
    (m) => !conflictGroups.has(`mcp:${m.server.name}`),
  );
  const unmanagedSkills = snapshot.foundSkills.filter(
    (s) => !conflictGroups.has(`skills:${s.name}`),
  );

  const openPath = (path: string) =>
    void api.openPath(path).catch((e) => notify(errorMessage(e)));

  const openImport = (kind: Kind, name: string) => {
    onClose();
    onDialog({ type: "import", kind, name });
  };

  const hasNothing =
    !diagnostics.length &&
    !conflictGroups.size &&
    !unmanagedMcp.length &&
    !unmanagedSkills.length;

  return (
    <Modal
      title="待处理中心"
      subtitle="查看写入异常、同名冲突与本机未托管资源。"
      onClose={onClose}
      busy={Boolean(busy)}
      side
    >
      <div className="attention-drawer-body">
        {hasNothing ? (
          <Note>当前没有需要处理的异常、冲突或未托管配置。</Note>
        ) : null}

        {diagnostics.length ? (
          <section aria-label="同步与配置异常">
            <div className="section-title">
              同步与配置异常<span>{diagnostics.length} 项</span>
            </div>
            <div className="attention-card err">
              {diagnostics.map((d, i) => {
                const agent = d.agent
                  ? snapshot.agents.find((a) => a.id === d.agent)
                  : undefined;
                const configPath =
                  d.code === "unreadable_config" && agent
                    ? agent.mcpPath || agent.skillsPath
                    : null;
                return (
                  <div
                    key={`${d.kind}:${d.name || ""}:${d.agent || ""}:${i}`}
                    style={{
                      display: "flex",
                      alignItems: "flex-start",
                      justifyContent: "space-between",
                      gap: 10,
                    }}
                  >
                    <div style={{ minWidth: 0, fontSize: 13 }}>
                      <strong>
                        {d.name ? `${d.name} · ` : ""}
                        {agent ? agentLabel(agent) : d.agent || "配置检查"}
                      </strong>
                      <div style={{ color: "var(--secondary)", marginTop: 2 }}>
                        {d.message}
                      </div>
                    </div>
                    {configPath ? (
                      <button
                        type="button"
                        className="btn small"
                        onClick={() => openPath(configPath)}
                        title={shortPath(configPath, snapshot.home)}
                      >
                        <Icon name="external" />
                        打开文件
                      </button>
                    ) : null}
                  </div>
                );
              })}
              <div>
                <button
                  type="button"
                  className="btn small primary"
                  disabled={Boolean(busy)}
                  onClick={onSync}
                >
                  <Icon name="refresh" />
                  重试同步全部配置
                </button>
              </div>
            </div>
          </section>
        ) : null}

        {conflictGroups.size ? (
          <section aria-label="同名冲突">
            <div className="section-title">
              同名冲突<span>{conflictGroups.size} 组</span>
            </div>
            <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
              {[...conflictGroups.entries()].map(([key, items]) => {
                const { kind, name } = items[0];
                const managed = snapshot[kind].find((x) => x.name === name);
                return (
                  <div className="attention-card" key={key}>
                    <div className="attention-card-head">
                      <div
                        style={{
                          display: "flex",
                          alignItems: "center",
                          gap: 8,
                          minWidth: 0,
                        }}
                      >
                        <ToolIcon name={name} kind={kind} />
                        <strong>
                          {kind === "mcp" ? "MCP" : "Skill"} ·{" "}
                          {displayName(name, kind)}
                        </strong>
                      </div>
                      <button
                        type="button"
                        className="btn small primary"
                        disabled={Boolean(busy)}
                        onClick={() => openImport(kind, name)}
                      >
                        解决冲突
                      </button>
                    </div>
                    <div className="conflict-compare">
                      <div className="conflict-side">
                        <strong>Siu 资源库</strong>
                        <span>
                          {managed
                            ? summarizeResource(managed)
                            : "尚未入库（将选择一份本机副本导入）"}
                        </span>
                      </div>
                      <div className="conflict-side">
                        <strong>本机未托管副本</strong>
                        <span>
                          {items
                            .map((item) => {
                              const ag = snapshot.agents.find(
                                (a) => a.id === item.agent,
                              );
                              const label = ag ? agentLabel(ag) : item.agent;
                              return item.localSummary
                                ? `${label}：${item.localSummary}`
                                : label;
                            })
                            .join("；")}
                        </span>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        ) : null}

        {unmanagedMcp.length || unmanagedSkills.length ? (
          <section aria-label="本机未托管资源">
            <div className="section-title">
              本机未托管资源
              <span>{unmanagedMcp.length + unmanagedSkills.length} 项</span>
            </div>
            <div className="add-unmanaged-list">
              {unmanagedMcp.map((m) => (
                <div
                  className="add-unmanaged-item"
                  key={`mcp:${m.server.name}`}
                >
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 8,
                      minWidth: 0,
                    }}
                  >
                    <ToolIcon name={m.server.name} kind="mcp" />
                    <div style={{ minWidth: 0 }}>
                      <strong style={{ display: "block", fontSize: 13.5 }}>
                        {m.server.name}
                      </strong>
                      <span
                        style={{
                          fontSize: 12,
                          color: "var(--secondary)",
                          display: "inline-flex",
                          alignItems: "center",
                          gap: 4,
                          flexWrap: "wrap",
                        }}
                      >
                        发现于{" "}
                        {m.agents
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
                    data-import={`mcp:${m.server.name}`}
                    disabled={Boolean(busy)}
                    onClick={() => openImport("mcp", m.server.name)}
                  >
                    <Icon name="download" />
                    导入管理
                  </button>
                </div>
              ))}
              {unmanagedSkills.map((s) => (
                <div className="add-unmanaged-item" key={`skills:${s.name}`}>
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 8,
                      minWidth: 0,
                    }}
                  >
                    <ToolIcon name={s.name} kind="skills" />
                    <div style={{ minWidth: 0 }}>
                      <strong style={{ display: "block", fontSize: 13.5 }}>
                        {s.name}
                      </strong>
                      <span
                        style={{
                          fontSize: 12,
                          color: "var(--secondary)",
                          display: "inline-flex",
                          alignItems: "center",
                          gap: 4,
                          flexWrap: "wrap",
                        }}
                      >
                        发现于{" "}
                        {s.at
                          .map((loc) => {
                            const ag = snapshot.agents.find(
                              (a) => a.id === loc.agent,
                            );
                            return ag ? agentLabel(ag) : loc.agent;
                          })
                          .join("、")}
                      </span>
                    </div>
                  </div>
                  <button
                    type="button"
                    className="btn small"
                    data-import={`skills:${s.name}`}
                    disabled={Boolean(busy)}
                    onClick={() => openImport("skills", s.name)}
                  >
                    <Icon name="download" />
                    导入管理
                  </button>
                </div>
              ))}
            </div>
          </section>
        ) : null}

        {snapshot.agents.some((a) => a.detected) ? null : (
          <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
            <Avatar agent={{ id: "agents", name: "提示" }} />
            <span style={{ fontSize: 12.5, color: "var(--muted)" }}>
              安装并首次运行 Agent 后点击刷新即可检测。
            </span>
          </div>
        )}
      </div>
    </Modal>
  );
}
