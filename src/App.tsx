import { Component, useCallback, useEffect, useState } from "react";
import type { ErrorInfo, ReactNode } from "react";
import { Avatar, Brand, Icon } from "./icons";
import type { IconName } from "./icons";
import type {
  Agent,
  DialogState,
  Kind,
  MutationResult,
  Page,
  Resource,
  SkillBatchResult,
} from "./types";
import { isMcp, pendingResources } from "./utils";
import { useApplication } from "./useApp";
import { Library } from "./components/Library";
import { AgentInstructions } from "./components/AgentInstructions";
import { AgentsPage, SettingsPage } from "./components/Pages";
import { Dialogs } from "./components/Forms";

class ErrorBoundary extends Component<
  { children: ReactNode },
  { error: string }
> {
  state = { error: "" };
  static getDerivedStateFromError(error: Error) {
    return { error: error.message };
  }
  componentDidCatch(_error: Error, _info: ErrorInfo) {}
  render() {
    return this.state.error ? (
      <div className="fatal-error">
        <Icon name="warning" />
        <h1>界面遇到问题</h1>
        <p>{this.state.error}</p>
        <button className="btn primary" onClick={() => location.reload()}>
          重新载入
        </button>
      </div>
    ) : (
      this.props.children
    );
  }
}

function Application() {
  const app = useApplication(),
    { snapshot, busy } = app;
  const [page, setPage] = useState<Page>("mcp"),
    [agentFilter, setAgentFilter] = useState(""),
    [selected, setSelected] = useState(""),
    [dialog, setDialog] = useState<DialogState | null>(null);

  const navigate = useCallback((next: Page) => {
    setPage(next);
    setAgentFilter("");
    setSelected("");
  }, []);

  const openResource = (kind: Kind, name: string) => {
    setPage(kind);
    setSelected(name);
    setAgentFilter("");
  };

  const openAgent = (kind: Kind, id: string) => {
    setPage(kind);
    setAgentFilter(id);
    setSelected(
      (kind === "mcp" ? snapshot?.mcp : snapshot?.skills)?.find((x) =>
        x.agents.includes(id),
      )?.name || "",
    );
  };

  const agentClick = (id: string) => {
    if (agentFilter === id) {
      setAgentFilter("");
      return;
    }
    if (page === "instructions") {
      setAgentFilter(id);
      return;
    }
    const kind: Kind = page === "skills" ? "skills" : "mcp";
    openAgent(kind, id);
  };

  const perform = async (
    method: string,
    params: Record<string, unknown>,
    label: string,
  ) => {
    try {
      await app.mutate(method, params, label);
    } catch {
      /* A persistent error banner contains the details. */
    }
  };

  // Safe single-agent membership toggle: never silently resumes all agents on a paused resource.
  const onAllocation = (entry: Resource, agent: Agent) => {
    const kind: Kind = isMcp(entry) ? "mcp" : "skills",
      chosen = entry.agents.includes(agent.id);
    void perform(
      "set_agents",
      {
        kind,
        name: entry.name,
        agents: chosen
          ? entry.agents.filter((x) => x !== agent.id)
          : [...entry.agents, agent.id],
      },
      (chosen ? "移除 " : "配置 ") + entry.name + " · " + agent.name,
    );
  };

  const onRemoveAgent = (entry: Resource, agent: Agent) => {
    const kind: Kind = isMcp(entry) ? "mcp" : "skills";
    void perform(
      "set_agents",
      {
        kind,
        name: entry.name,
        agents: entry.agents.filter((x) => x !== agent.id),
      },
      "移除 " + entry.name + " · " + agent.name,
    );
  };

  const onPause = (entry: Resource) =>
    void perform(
      "set_enabled",
      {
        kind: isMcp(entry) ? "mcp" : "skills",
        name: entry.name,
        enabled: !entry.enabled,
      },
      (entry.enabled ? "暂停 " : "恢复 ") + entry.name,
    );

  const onSync = () => void perform("sync", {}, "重新同步配置");

  const done = (result: MutationResult, title = "") => {
    if (result.log || result.report.issues.length)
      setDialog({ type: "result", result, title: title || result.message });
    else setDialog(null);
  };

  const issues = [...new Set([...app.alert, ...(snapshot?.issues || [])])];
  const pending = snapshot && pendingResources(snapshot);
  const conflictsCount = pending?.conflictGroups.size || 0;
  const unmanagedCount = pending
    ? pending.unmanagedMcp.length + pending.unmanagedSkills.length
    : 0;
  const attentionTotal = issues.length + conflictsCount + unmanagedCount;

  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      if (
        event.defaultPrevented ||
        dialog ||
        document.querySelector('[aria-modal="true"]')
      )
        return;
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "r") {
        event.preventDefault();
        if (!busy) void app.refresh();
        return;
      }
      if (
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        ["INPUT", "TEXTAREA", "SELECT"].includes(
          (event.target as HTMLElement).tagName,
        )
      )
        return;
      if (event.key === "/") {
        const input = document.querySelector<HTMLInputElement>("[data-search]");
        if (input) {
          event.preventDefault();
          input.focus();
        }
      } else if (event.key === "1") navigate("mcp");
      else if (event.key === "2") navigate("skills");
      else if (event.key === "3") navigate("instructions");
      else if (event.key === "4") navigate("agents");
      else if (event.key === "5") navigate("settings");
      else if (event.key.toLowerCase() === "a" && !busy) {
        const addBtn = document.querySelector<HTMLButtonElement>("[data-add]");
        if (addBtn) addBtn.click();
        else
          setDialog({
            type: "add",
            kind: page === "skills" ? "skills" : "mcp",
            tab: "market",
          });
      } else if (event.key === "?") setDialog({ type: "shortcuts" });
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [dialog, busy, navigate, app.refresh, page]);

  const detectedAgents =
    snapshot?.agents.filter((a) => a.detected && a.id !== "agents") || [];
  const activeKind: Kind = page === "skills" ? "skills" : "mcp";
  const pageTitle: Record<Page, string> = {
    mcp: "MCP 服务",
    skills: "Skills",
    instructions: "指令文件",
    agents: "本机 Agent",
    settings: "设置",
  };
  const activeFilterAgent = detectedAgents.find((a) => a.id === agentFilter);

  const cycleTheme = () =>
    app.setTheme(
      app.theme === "light"
        ? "dark"
        : app.theme === "dark"
          ? "system"
          : "light",
    );
  const themeLabel =
    app.theme === "light" ? "浅色" : app.theme === "dark" ? "深色" : "跟随系统";

  const nav = (
    id: Page,
    glyph: IconName,
    label: string,
    count?: number,
    attention = false,
  ) => (
    <button
      className={"nav-button " + (page === id ? "active" : "")}
      onClick={() => navigate(id)}
      title={label}
      aria-label={label}
      aria-current={page === id ? "page" : undefined}
    >
      <Icon name={glyph} />
      <span className="nav-text">{label}</span>
      {attention ? <span className="nav-dot" aria-hidden="true" /> : null}
      {count !== undefined ? <span className="nav-count">{count}</span> : null}
    </button>
  );

  return (
    <div className="window">
      <div className="app-content">
        <header className="titlebar">
          <div className="window-title">
            <strong>siu</strong>
            <span className="title-sep">/</span>
            <span>{pageTitle[page]}</span>
            {activeFilterAgent ? (
              <>
                <span className="title-sep">/</span>
                <span className="title-accent">{activeFilterAgent.name}</span>
              </>
            ) : null}
          </div>
          <div className="titlebar-right">
            <Icon name="lock" />
            <span>本地配置</span>
          </div>
        </header>
        <div className="shell">
          <aside className="sidebar" aria-label="应用导航">
            <div className="brand">
              <Brand />
              <div className="brand-copy">
                <span className="wordmark">siu</span>
                <span className="brand-caption">工作台</span>
              </div>
            </div>
            <div className="nav-group">
              <p className="nav-label">工作区</p>
              {nav(
                "mcp",
                "plug",
                "MCP 服务",
                snapshot?.mcp.length,
                Boolean(snapshot?.foundMcp.length),
              )}
              {nav(
                "skills",
                "skill",
                "Skills",
                snapshot?.skills.length,
                Boolean(snapshot?.foundSkills.length),
              )}
              {nav(
                "instructions",
                "file",
                "指令文件",
                snapshot?.instructions?.length,
                Boolean(
                  snapshot?.instructions?.some(
                    (i) => i.status === "unavailable",
                  ),
                ),
              )}
              {nav(
                "agents",
                "monitor",
                "本机 Agent",
                snapshot ? detectedAgents.length : undefined,
              )}
            </div>

            {detectedAgents.length > 0 ? (
              <>
                <div className="agents-heading">
                  <span>按 Agent 筛选</span>
                  <div className="actions">
                    <button
                      className="tiny-button"
                      disabled={Boolean(busy)}
                      onClick={() => void app.refresh()}
                      aria-label="重新扫描 Agent"
                      title="重新扫描本机 Agent 与配置"
                    >
                      <Icon name="refresh" />
                    </button>
                  </div>
                </div>
                <div className="agents-list">
                  {detectedAgents.map((a) => {
                    const activeCount =
                      page === "instructions"
                        ? snapshot?.instructions?.filter(
                            (i) => i.agent === a.id,
                          ).length
                        : (activeKind === "mcp"
                            ? snapshot?.mcp
                            : snapshot?.skills
                          )?.filter((x) => x.agents.includes(a.id)).length;
                    return (
                      <button
                        key={a.id}
                        className={
                          "nav-button agent-nav " +
                          (agentFilter === a.id ? "active" : "")
                        }
                        onClick={() => agentClick(a.id)}
                        aria-label={"筛选 " + a.name + " 的资源"}
                        aria-pressed={agentFilter === a.id}
                        title={
                          agentFilter === a.id
                            ? "再次点击清除 " + a.name + " 筛选"
                            : "只看分配给 " + a.name + " 的资源"
                        }
                      >
                        <Avatar agent={a} />
                        <span className="nav-text">{a.name}</span>
                        <span className="nav-count">{activeCount ?? 0}</span>
                      </button>
                    );
                  })}
                </div>
              </>
            ) : (
              <div className="agents-list" />
            )}

            <div className="sidebar-bottom">
              <div
                className={"saved " + (issues.length ? "has-issues" : "")}
                title={busy || issues[0] || "资源库已读取，变更时写入本机配置"}
              >
                {busy ? (
                  <Icon name="spinner" />
                ) : (
                  <span className="saved-dot" />
                )}
                <span className="saved-text">
                  {busy
                    ? "正在处理…"
                    : issues.length
                      ? `${issues.length} 项配置需处理`
                      : snapshot
                        ? "本机配置已就绪"
                        : "正在连接…"}
                </span>
              </div>
              {nav("settings", "settings", "设置")}
              <div className="sidebar-utils">
                <button
                  className="nav-button util-button"
                  onClick={() => setDialog({ type: "shortcuts" })}
                  title="快捷键"
                  aria-label="快捷键"
                >
                  <Icon name="terminal" />
                  <span className="nav-text">快捷键</span>
                  <kbd className="shortcut">?</kbd>
                </button>
                <button
                  className="icon-button theme-quick"
                  onClick={cycleTheme}
                  title={"切换界面主题（当前：" + themeLabel + "）"}
                  aria-label={"切换界面主题（当前：" + themeLabel + "）"}
                >
                  <Icon
                    name={
                      app.theme === "light"
                        ? "sun"
                        : app.theme === "dark"
                          ? "moon"
                          : "monitor"
                    }
                  />
                </button>
              </div>
            </div>
          </aside>
          <main className="main" aria-busy={Boolean(busy)}>
            {snapshot ? (
              <>
                {attentionTotal > 0 ? (
                  <section
                    className={
                      "attention-bar" + (issues.length ? " has-errors" : "")
                    }
                    role={issues.length ? "alert" : "region"}
                    aria-label="待处理状态"
                  >
                    <div className="attention-summary">
                      <strong>需关注</strong>
                      {issues.length ? (
                        <span className="attention-pill danger">
                          同步异常 {issues.length} 项
                        </span>
                      ) : null}
                      {conflictsCount ? (
                        <span className="attention-pill warn">
                          同名冲突 {conflictsCount} 组
                        </span>
                      ) : null}
                      {unmanagedCount ? (
                        <span className="attention-pill">
                          本机未托管 {unmanagedCount} 项
                        </span>
                      ) : null}
                    </div>
                    <div className="attention-actions">
                      {issues.length ? (
                        <>
                          <button
                            type="button"
                            className="btn small"
                            disabled={Boolean(busy)}
                            onClick={onSync}
                          >
                            <Icon name="refresh" />
                            重试同步
                          </button>
                          <button
                            type="button"
                            className="icon-button"
                            disabled={Boolean(busy)}
                            onClick={() => void app.refresh()}
                            aria-label="重新读取配置"
                          >
                            <Icon name="undo" />
                          </button>
                        </>
                      ) : null}
                      <button
                        type="button"
                        className="btn small primary"
                        disabled={Boolean(busy)}
                        onClick={() => setDialog({ type: "attention" })}
                      >
                        统一处理 ({attentionTotal})
                      </button>
                    </div>
                  </section>
                ) : null}

                {page === "mcp" || page === "skills" ? (
                  <Library
                    key={page}
                    snapshot={snapshot}
                    kind={page}
                    agentFilter={agentFilter}
                    onClearAgent={() => {
                      setAgentFilter("");
                      setSelected("");
                    }}
                    selected={selected}
                    onSelect={setSelected}
                    onDialog={setDialog}
                    onAllocation={onAllocation}
                    onRemoveAgent={onRemoveAgent}
                    onSync={onSync}
                    onPause={onPause}
                    onBatch={(action, names, agents) =>
                      app.mutate<SkillBatchResult>(
                        "batch_skills",
                        { action, names, agents },
                        `批量操作 ${names.length} 项 Skills`,
                      )
                    }
                    busy={busy}
                    notify={app.notify}
                  />
                ) : page === "instructions" ? (
                  <AgentInstructions
                    snapshot={snapshot}
                    busy={busy}
                    mutate={app.mutate}
                    onDone={done}
                    onRefresh={() => void app.refresh()}
                    agentFilter={agentFilter}
                    onClearAgent={() => setAgentFilter("")}
                    notify={app.notify}
                  />
                ) : page === "agents" ? (
                  <AgentsPage
                    snapshot={snapshot}
                    busy={busy}
                    onRefresh={() => void app.refresh()}
                    onOpen={openAgent}
                    onOpenAttention={() => setDialog({ type: "attention" })}
                    notify={app.notify}
                  />
                ) : (
                  <SettingsPage
                    snapshot={snapshot}
                    info={app.info}
                    theme={app.theme}
                    setTheme={app.setTheme}
                    notify={app.notify}
                    busy={busy}
                    onDialog={setDialog}
                    mutate={app.mutate}
                    onDone={done}
                  />
                )}
              </>
            ) : (
              <div className="startup-state" role="status">
                <Icon name={app.loading ? "spinner" : "warning"} />
                <h1>{app.loading ? "正在读取本机资源库" : "无法读取资源库"}</h1>
                <p>
                  {app.loading
                    ? "检测 Agent 并读取 MCP 与 Skills 配置…"
                    : app.alert.join("\n")}
                </p>
                {!app.loading ? (
                  <button
                    className="btn primary"
                    onClick={() => void app.refresh()}
                  >
                    <Icon name="refresh" />
                    重新读取
                  </button>
                ) : null}
              </div>
            )}
          </main>
        </div>
      </div>
      {dialog && snapshot ? (
        <Dialogs
          key={
            dialog.type +
            (dialog.type === "server"
              ? dialog.entry?.name || "new"
              : dialog.type === "market-server"
                ? dialog.entry.id
                : dialog.type === "delete"
                  ? dialog.entry.name
                  : dialog.type === "add"
                    ? dialog.kind + (dialog.tab || "")
                    : "")
          }
          dialog={dialog}
          snapshot={snapshot}
          issues={issues}
          mutate={app.mutate}
          busy={busy}
          onClose={() => setDialog(null)}
          onDone={done}
          onOpen={openResource}
          onOpenDialog={setDialog}
          onSync={onSync}
          notify={app.notify}
        />
      ) : null}
      <div aria-live="polite">
        {app.toast ? (
          <div className="toast">
            <Icon name="info" />
            <span>{app.toast}</span>
          </div>
        ) : null}
      </div>
      {busy ? (
        <div className="operation-status" role="status">
          <Icon name="spinner" />
          <span>{busy}…</span>
        </div>
      ) : null}
    </div>
  );
}

export default function App() {
  return (
    <ErrorBoundary>
      <Application />
    </ErrorBoundary>
  );
}
