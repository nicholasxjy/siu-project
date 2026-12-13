import { lazy, Suspense, useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import type { Agent, DialogState, Kind, Resource, Snapshot } from "../types";
import {
  agentLabel,
  description,
  displayName,
  findDiagnostic,
  isMcp,
  redactServer,
  relativeTime,
  shortPath,
  sourceLabel,
  stateLabel,
} from "../utils";
import { Avatar, Icon, ToolIcon } from "../icons";
import { Modal, Note } from "./Modal";
import { SkillVersions } from "./SkillVersions";

const SkillPreview = lazy(() => import("./SkillPreview"));

interface Props {
  entry: Resource;
  kind: Kind;
  snapshot: Snapshot;
  open: boolean;
  onClose: () => void;
  onAllocation: (entry: Resource, agent: Agent) => void;
  onPause: (entry: Resource) => void;
  onDialog: (dialog: DialogState) => void;
  onSync?: () => void;
  onInspectError?: (entry: Resource, agent: Agent) => void;
  showAllocationControls?: boolean;
  busy: string;
  notify: (message: string) => void;
}
export function Inspector({
  entry,
  kind,
  snapshot,
  open,
  onClose,
  onAllocation,
  onPause,
  onDialog,
  onSync,
  onInspectError,
  showAllocationControls = true,
  busy,
  notify,
}: Props) {
  const [compact, setCompact] = useState(
    () => matchMedia("(max-width: 1180px)").matches,
  );
  useEffect(() => {
    const media = matchMedia("(max-width: 1180px)");
    const update = () => setCompact(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);
  const [tab, setTab] = useState("overview"),
    [content, setContent] = useState<{ content: string; path: string } | null>(
      null,
    ),
    [contentError, setContentError] = useState("");
  useEffect(() => {
    setTab("overview");
    setContent(null);
    setContentError("");
  }, [entry.name, kind]);
  useEffect(() => {
    if (tab !== "config" || kind !== "skills") return;
    let active = true;
    setContent(null);
    setContentError("");
    void api
      .request<{ content: string; path: string }>("skill_content", {
        name: entry.name,
      })
      .then((value) => {
        if (active) setContent(value);
      })
      .catch((e) => {
        if (active) setContentError(errorMessage(e));
      });
    return () => {
      active = false;
    };
  }, [tab, entry.name, kind, isMcp(entry) ? "" : entry.hash]);
  const agents = snapshot.agents.filter(
      (a) =>
        (a.detected || entry.agents.includes(a.id)) &&
        (kind === "mcp" ? a.mcpPath : a.skillsPath) &&
        a.id !== "agents",
    ),
    sharedAgent = snapshot.agents.find((a) => a.id === "agents"),
    configured = Object.values(entry.states).filter((x) => x === "on").length,
    failures = Object.values(entry.states).filter((x) => x === "error").length;
  const openPath = (path: string) =>
    void api.openPath(path).catch((e) => notify(errorMessage(e)));
  const copyConfig = () => {
    if (!isMcp(entry)) return;
    const text = JSON.stringify(redactServer(entry), null, 2);
    void navigator.clipboard
      ?.writeText(text)
      .then(() => notify("已复制配置预览（凭据已隐藏）"))
      .catch(() => notify("无法访问剪贴板"));
  };
  const showSwitches = compact || showAllocationControls;
  const summaryTargets = agents.filter(
    (a) => entry.agents.includes(a.id) || entry.states[a.id] === "error",
  );
  const handleAgentControl = (a: Agent) => {
    const state = entry.states[a.id] || "off";
    if (state === "error" && onInspectError) {
      onInspectError(entry, a);
      return;
    }
    onAllocation(entry, a);
  };
  const panel = (
    <aside className="inspector" aria-label="资源详情">
      <div className="inspector-content">
        <div className="inspector-top">
          <div className="inspector-heading">
            <div className="inspector-identity">
              <ToolIcon name={entry.name} kind={kind} large />
              <div className="inspector-title-wrap">
                <h2 title={entry.name}>{displayName(entry.name, kind)}</h2>
                <div className="meta-line">
                  <Icon name={kind === "skills" ? "branch" : "plug"} />
                  <span title={sourceLabel(entry)}>
                    {shortPath(sourceLabel(entry), snapshot.home)}
                  </span>
                </div>
              </div>
            </div>
            <button
              className="btn small"
              disabled={Boolean(busy) || (!isMcp(entry) && !entry.source)}
              onClick={() =>
                onDialog(
                  isMcp(entry)
                    ? { type: "server", entry }
                    : { type: "update", kind: "skills", name: entry.name },
                )
              }
              aria-label={kind === "mcp" ? "编辑服务" : "更新 Skill"}
            >
              <Icon name={kind === "mcp" ? "edit" : "refresh"} />
              {kind === "mcp" ? "编辑" : "更新"}
            </button>
          </div>
          <p className="description">
            {description(entry) || "该资源没有提供描述，可查看配置或来源文件。"}
          </p>
          <div className="inspector-badges">
            <span className="pill">
              <Icon
                name={
                  kind === "skills"
                    ? "skill"
                    : isMcp(entry) && entry.transport !== "stdio"
                      ? "external"
                      : "terminal"
                }
              />
              {isMcp(entry)
                ? entry.transport === "stdio"
                  ? "stdio 本地命令"
                  : entry.transport.toUpperCase() + " 远程服务"
                : "Skill"}
            </span>
            {!isMcp(entry) ? (
              <span className="pill">
                上次更新：{relativeTime(entry.updated)}
              </span>
            ) : null}
          </div>
          {!isMcp(entry) ? (
            <SkillVersions entry={entry} libraryRoot={snapshot.root} />
          ) : null}
        </div>
        <div
          className={
            "detail-status " +
            (!entry.enabled
              ? "paused-note"
              : failures
                ? "error-note"
                : !configured
                  ? "neutral-note"
                  : "")
          }
        >
          <Icon
            name={
              !entry.enabled
                ? "pause"
                : failures
                  ? "warning"
                  : configured
                    ? "check"
                    : "info"
            }
          />
          <span style={{ flex: 1 }}>
            {!entry.enabled
              ? "已暂停 · 已保留 " + entry.agents.length + " 个 Agent 分配"
              : failures
                ? failures + " 个目标写入未完成"
                : configured
                  ? "已启用 · 已同步到 " + configured + " 个 Agent"
                  : "尚未分配给任何 Agent"}
          </span>
          {failures && onSync ? (
            <button
              type="button"
              className="btn small"
              disabled={Boolean(busy)}
              onClick={onSync}
            >
              重试同步
            </button>
          ) : null}
        </div>
        <div className="detail-tabs" role="tablist" aria-label="资源详情内容">
          <button
            role="tab"
            aria-selected={tab === "overview"}
            className={"detail-tab " + (tab === "overview" ? "active" : "")}
            onClick={() => setTab("overview")}
          >
            概览
          </button>
          <button
            role="tab"
            aria-selected={tab === "config"}
            className={"detail-tab " + (tab === "config" ? "active" : "")}
            onClick={() => setTab("config")}
          >
            {kind === "mcp" ? "配置" : "内容预览"}
          </button>
        </div>
        {tab === "overview" ? (
          <div className="detail-section">
            <div className="section-title">
              {showSwitches ? "分配给 Agent" : "落盘目标与状态"}
              <span>{entry.agents.length} 个目标</span>
            </div>
            {showSwitches ? (
              agents.length ? (
                <div className="agent-setting-list">
                  {agents.map((a) => {
                    const chosen = entry.agents.includes(a.id),
                      state = entry.states[a.id] || "off",
                      blocked = state.startsWith("unsupported:");
                    return (
                      <div className="agent-setting" key={a.id}>
                        <Avatar agent={a} />
                        <div className="agent-setting-info">
                          <div className="agent-setting-name">
                            {agentLabel(a)}
                            {!a.detected ? (
                              <span className="inline-label">未检测到</span>
                            ) : null}
                          </div>
                          <div
                            className={
                              "agent-setting-path " +
                              (state === "error" ? "error-text" : "")
                            }
                            title={
                              state === "error"
                                ? findDiagnostic(
                                    snapshot,
                                    kind,
                                    entry.name,
                                    a.id,
                                  )
                                : (kind === "mcp" ? a.mcpPath : a.skillsPath) ||
                                  ""
                            }
                          >
                            {blocked
                              ? stateLabel(state)
                              : state === "error"
                                ? findDiagnostic(
                                    snapshot,
                                    kind,
                                    entry.name,
                                    a.id,
                                  )
                                : shortPath(
                                    (kind === "mcp"
                                      ? a.mcpPath
                                      : a.skillsPath) || "",
                                    snapshot.home,
                                  )}
                          </div>
                        </div>
                        <button
                          role="switch"
                          aria-checked={state === "on"}
                          disabled={Boolean(busy) || (blocked && !chosen)}
                          className={
                            "switch " +
                            (state === "on"
                              ? "checked"
                              : state === "paused"
                                ? "checked paused-switch"
                                : state === "error"
                                  ? "error-switch"
                                  : "")
                          }
                          aria-label={
                            displayName(entry.name, kind) +
                            " 分配给 " +
                            agentLabel(a)
                          }
                          title={stateLabel(state)}
                          onClick={() => handleAgentControl(a)}
                        />
                      </div>
                    );
                  })}
                </div>
              ) : (
                <Note>
                  未检测到可用 Agent。安装并首次运行 Agent 后，在「本机
                  Agent」刷新扫描。
                </Note>
              )
            ) : summaryTargets.length ? (
              <div className="path-list">
                {summaryTargets.map((a) => {
                  const state = entry.states[a.id] || "off",
                    targetPath =
                      (kind === "mcp" ? a.mcpPath : a.skillsPath) || "";
                  return (
                    <button
                      type="button"
                      className="path-button"
                      key={a.id}
                      onClick={() => targetPath && openPath(targetPath)}
                      title={
                        state === "error"
                          ? findDiagnostic(snapshot, kind, entry.name, a.id)
                          : targetPath
                      }
                    >
                      <Avatar agent={a} />
                      <div className="path-button-copy">
                        <strong>{agentLabel(a)}</strong>
                        <span className={state === "error" ? "error-text" : ""}>
                          {state === "error"
                            ? findDiagnostic(snapshot, kind, entry.name, a.id)
                            : shortPath(targetPath, snapshot.home)}
                        </span>
                      </div>
                      <span
                        className={
                          "sync-pill " +
                          (state === "on"
                            ? "ok"
                            : state === "paused"
                              ? "paused"
                              : state === "error"
                                ? "err"
                                : "")
                        }
                      >
                        {stateLabel(state)}
                      </span>
                    </button>
                  );
                })}
              </div>
            ) : (
              <Note>点击左侧矩阵圆格分配目标 Agent。</Note>
            )}
            <p className="inspector-hint">
              {entry.enabled
                ? "变更会即时写入本机配置文件，部分 Agent 需重载生效。"
                : "当前处于全局暂停；点击矩阵可单独增减保留目标，点击下方「恢复所有分配」重新同步。"}
            </p>
            {kind === "skills" && sharedAgent ? (
              <details
                className="shared-box"
                open={entry.agents.includes("agents")}
              >
                <summary>
                  共享目录（~/.agents/skills）
                  {entry.agents.includes("agents") ? " · 已分配" : " · 可选"}
                </summary>
                <p style={{ margin: "6px 0 8px" }}>
                  部分 Agent
                  会同时读取此共享目录，若已单独分配可能出现重复展示。
                </p>
                <div className="agent-setting" style={{ padding: "6px 0" }}>
                  <Avatar agent={sharedAgent} />
                  <div className="agent-setting-info">
                    <div className="agent-setting-name">
                      {agentLabel(sharedAgent)}
                    </div>
                    <div className="agent-setting-path">
                      {shortPath(sharedAgent.skillsPath || "", snapshot.home)}
                    </div>
                  </div>
                  <button
                    role="switch"
                    aria-checked={entry.states.agents === "on"}
                    disabled={Boolean(busy)}
                    className={
                      "switch " +
                      (entry.states.agents === "on"
                        ? "checked"
                        : entry.states.agents === "paused"
                          ? "checked paused-switch"
                          : entry.states.agents === "error"
                            ? "error-switch"
                            : "")
                    }
                    aria-label={
                      displayName(entry.name, kind) + " 分配给 共享目录"
                    }
                    onClick={() => handleAgentControl(sharedAgent)}
                  />
                </div>
              </details>
            ) : null}
          </div>
        ) : (
          <div className="detail-section">
            {isMcp(entry) ? (
              <>
                <div className="section-title">
                  <span>配置预览（凭据已隐藏）</span>
                  <button
                    className="text-button copy-config"
                    onClick={copyConfig}
                  >
                    <Icon name="copy" />
                    复制
                  </button>
                </div>
                <pre className="config-preview">
                  {JSON.stringify(redactServer(entry), null, 2)}
                </pre>
                <p className="inspector-hint">
                  环境变量和请求头的值默认遮蔽；点击右上角「编辑」可查看和修改。
                </p>
                {snapshot.agents.some(
                  (a) => entry.agents.includes(a.id) && a.mcpPath,
                ) ? (
                  <>
                    <div className="section-title" style={{ marginTop: 20 }}>
                      已写入的配置文件
                    </div>
                    <div className="path-list">
                      {snapshot.agents
                        .filter((a) => entry.agents.includes(a.id) && a.mcpPath)
                        .map((a) => (
                          <button
                            className="path-button"
                            key={a.id}
                            onClick={() => openPath(a.mcpPath!)}
                            title={a.mcpPath!}
                          >
                            <Avatar agent={a} />
                            <div className="path-button-copy">
                              <strong>{agentLabel(a)}</strong>
                              <span>
                                {shortPath(a.mcpPath!, snapshot.home)}
                              </span>
                            </div>
                            <Icon name="external" />
                          </button>
                        ))}
                    </div>
                  </>
                ) : null}
              </>
            ) : contentError ? (
              <Note warning>
                {contentError}
                <button
                  className="text-button"
                  onClick={() => {
                    setTab("overview");
                    queueMicrotask(() => setTab("config"));
                  }}
                >
                  重试读取
                </button>
              </Note>
            ) : content ? (
              <>
                <Suspense
                  fallback={<div className="inline-loading">正在加载预览…</div>}
                >
                  <SkillPreview content={content.content} notify={notify} />
                </Suspense>
                <button
                  className="btn small wide"
                  style={{ marginTop: 15 }}
                  onClick={() => openPath(content.path)}
                >
                  <Icon name="external" />
                  打开 SKILL.md
                </button>
              </>
            ) : (
              <div className="inline-loading">
                <Icon name="spinner" />
                正在读取 SKILL.md…
              </div>
            )}
          </div>
        )}
      </div>
      <div className="detail-bottom">
        <button
          className="btn"
          disabled={Boolean(busy)}
          onClick={() => onPause(entry)}
        >
          <Icon name={entry.enabled ? "pause" : "play"} />
          {entry.enabled ? "暂停所有分配" : "恢复所有分配"}
        </button>
        <button
          className="icon-button"
          disabled={Boolean(busy)}
          onClick={() => onDialog({ type: "delete", kind, entry })}
          aria-label={"删除 " + displayName(entry.name, kind)}
          title="删除"
        >
          <Icon name="trash" />
        </button>
      </div>
    </aside>
  );
  return compact ? (
    open ? (
      <Modal title="资源详情" onClose={onClose} busy={Boolean(busy)} side>
        {panel}
      </Modal>
    ) : null
  ) : (
    panel
  );
}
