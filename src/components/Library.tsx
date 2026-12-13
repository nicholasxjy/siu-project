import { useDeferredValue, useEffect, useMemo, useState } from "react";
import type {
  Agent,
  DialogState,
  Kind,
  Resource,
  RunSkillBatch,
  Snapshot,
} from "../types";
import {
  agentLabel,
  description,
  displayName,
  findDiagnostic,
  groupName,
  isMcp,
  shortPath,
  stateLabel,
} from "../utils";
import { Avatar, Icon, ToolIcon } from "../icons";
import type { IconName } from "../icons";
import { Inspector } from "./Inspector";
import { SelectionCheckbox, SkillBatch } from "./SkillBatch";

interface Props {
  snapshot: Snapshot;
  kind: Kind;
  agentFilter: string;
  onClearAgent: () => void;
  selected: string;
  onSelect: (name: string) => void;
  onDialog: (dialog: DialogState) => void;
  onDiscover?: () => void;
  onAllocation: (entry: Resource, agent: Agent) => void;
  onRemoveAgent?: (entry: Resource, agent: Agent) => void;
  onSync?: () => void;
  onPause: (entry: Resource) => void;
  onBatch: RunSkillBatch;
  busy: string;
  notify: (message: string) => void;
}
export function Library({
  snapshot,
  kind,
  agentFilter,
  onClearAgent,
  selected,
  onSelect,
  onDialog,
  onDiscover,
  onAllocation,
  onRemoveAgent,
  onSync,
  onPause,
  onBatch,
  busy,
  notify,
}: Props) {
  const [query, setQuery] = useState(""),
    [status, setStatus] = useState("all"),
    [drawer, setDrawer] = useState(false),
    [preferredView, setPreferredView] = useState<"auto" | "matrix" | "list">(
      "auto",
    ),
    [diagTarget, setDiagTarget] = useState<{
      entryName: string;
      agent: Agent;
    } | null>(null),
    [compact, setCompact] = useState(
      () => matchMedia("(max-width: 1180px)").matches,
    ),
    [collapsed, setCollapsed] = useState<Set<string>>(() => {
      try {
        return new Set(
          JSON.parse(
            localStorage.getItem("siu.collapsed.v1") || "[]",
          ) as string[],
        );
      } catch {
        return new Set();
      }
    });
  useEffect(() => {
    const media = matchMedia("(max-width: 1180px)");
    const update = () => setCompact(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);
  const [checked, setChecked] = useState<Set<string>>(() => new Set());
  const deferredQuery = useDeferredValue(query);
  const deferred = (kind === "skills" ? query : deferredQuery)
      .trim()
      .toLowerCase(),
    entries: Resource[] = kind === "mcp" ? snapshot.mcp : snapshot.skills;
  const agents = useMemo(
    () =>
      snapshot.agents
        .filter(
          (a) =>
            a.detected &&
            (kind === "mcp" ? a.mcpPath : a.skillsPath) &&
            a.id !== "agents",
        )
        .concat(
          kind === "skills" && entries.some((x) => x.agents.includes("agents"))
            ? snapshot.agents.filter((a) => a.id === "agents")
            : [],
        ),
    [snapshot.agents, entries, kind],
  );
  const viewMode: "matrix" | "list" =
    preferredView === "auto"
      ? compact || agents.length > 6
        ? "list"
        : "matrix"
      : preferredView;
  const shown = useMemo(
    () =>
      entries.filter(
        (entry) =>
          (
            entry.name +
            " " +
            description(entry) +
            " " +
            (!("transport" in entry) ? groupName(entry) : "")
          )
            .toLowerCase()
            .includes(deferred) &&
          (status === "all" ||
            (status === "paused"
              ? !entry.enabled
              : status === "error"
                ? Object.values(entry.states).includes("error")
                : entry.enabled)) &&
          (!agentFilter || entry.agents.includes(agentFilter)),
      ),
    [entries, deferred, status, agentFilter],
  );
  const checkedNames = shown
    .filter((item) => checked.has(item.name))
    .map((item) => item.name);
  useEffect(() => {
    setChecked((previous) => {
      if (!previous.size) return previous;
      const matching = shown.filter((item) => previous.has(item.name));
      return matching.length === previous.size
        ? previous
        : new Set(matching.map((item) => item.name));
    });
  }, [shown]);
  const checkbox = (label: string, items: Resource[]) => {
    const count = items.reduce(
      (sum, item) => sum + Number(checked.has(item.name)),
      0,
    );
    return (
      <SelectionCheckbox
        label={label}
        total={items.length}
        count={count}
        disabled={Boolean(busy)}
        onChange={() => {
          setChecked((previous) => {
            const next = new Set(previous);
            const remove = items.every((item) => previous.has(item.name));
            for (const item of items) {
              if (remove) next.delete(item.name);
              else next.add(item.name);
            }
            return next;
          });
        }}
      />
    );
  };
  const entry = shown.find((x) => x.name === selected) || shown[0],
    filterAgent = snapshot.agents.find((x) => x.id === agentFilter);
  const groups = useMemo(() => {
    const bySource = new Map<string, Resource[]>();
    if (kind === "skills") {
      for (const item of shown) {
        if (isMcp(item)) continue;
        const source = groupName(item);
        const items = bySource.get(source);
        if (items) items.push(item);
        else bySource.set(source, [item]);
      }
    }
    return [...bySource];
  }, [kind, shown]);
  useEffect(() => {
    try {
      localStorage.setItem("siu.collapsed.v1", JSON.stringify([...collapsed]));
    } catch {
      /* Optional display preference. */
    }
  }, [collapsed]);
  const pausedCount = entries.filter((x) => !x.enabled).length,
    errorCount = entries.filter((x) =>
      Object.values(x.states).includes("error"),
    ).length;
  const select = (name: string) => {
    onSelect(name);
    setDrawer(true);
  };
  const handleCellClick = (item: Resource, agent: Agent) => {
    const state = item.states[agent.id] || "off";
    if (state === "error") {
      onSelect(item.name);
      setDiagTarget({ entryName: item.name, agent });
      return;
    }
    setDiagTarget(null);
    onAllocation(item, agent);
  };
  const diagEntry = diagTarget
    ? entries.find((x) => x.name === diagTarget.entryName)
    : undefined;
  const openAddMarket = () => {
    if (onDiscover && kind === "mcp" && !entries.length) {
      onDialog({ type: "add", kind, tab: "market" });
      return;
    }
    onDialog({ type: "add", kind, tab: "market" });
  };
  const hasConflictFor = (name: string) =>
    Boolean(
      snapshot.conflicts?.some((c) => c.kind === kind && c.name === name),
    );

  const resourceRowInfo = (item: Resource) => {
    const hasError = Object.values(item.states).includes("error");
    const hasConflict = hasConflictFor(item.name);
    return (
      <div className="resource-cell">
        {kind === "skills" && checkbox(`选择 ${item.name}`, [item])}
        <ToolIcon name={item.name} kind={kind} />
        <button
          className="resource-title"
          aria-pressed={entry?.name === item.name}
          onClick={() => select(item.name)}
          title={item.name}
          aria-label={"查看 " + displayName(item.name, kind) + " 详情"}
        >
          <span className="resource-name-row">
            <span className="resource-name">
              {displayName(item.name, kind)}
            </span>
            {isMcp(item) ? (
              <span className="transport-tag">
                {item.transport === "stdio"
                  ? "stdio"
                  : item.transport.toUpperCase()}
              </span>
            ) : null}
            {!item.enabled ? (
              <span className="inline-label">已暂停</span>
            ) : null}
            {hasError ? (
              <span className="inline-label danger">写入未完成</span>
            ) : null}
            {hasConflict ? (
              <span className="inline-label">同名冲突</span>
            ) : null}
          </span>
          <span className="resource-description">
            {description(item) || "暂无描述"}
          </span>
        </button>
      </div>
    );
  };

  const resourceRows = (items: Resource[]) =>
    items.map((item) => {
      return (
        <tr
          key={item.name}
          data-checked={checked.has(item.name) || undefined}
          className={
            (entry?.name === item.name ? "selected " : "") +
            (!item.enabled ? "is-paused" : "")
          }
        >
          <td
            onClick={(event) => {
              if ((event.target as HTMLElement).closest("button, label, input"))
                return;
              select(item.name);
            }}
          >
            {resourceRowInfo(item)}
          </td>
          {agents.map((a) => {
            const state = item.states[a.id] || "off",
              chosen = item.agents.includes(a.id),
              unsupported = state.startsWith("unsupported:"),
              glyph: IconName =
                state === "on"
                  ? "check"
                  : state === "paused"
                    ? "pause"
                    : state === "error"
                      ? "warning"
                      : "check";
            return (
              <td key={a.id}>
                <button
                  disabled={Boolean(busy) || (unsupported && !chosen)}
                  className={
                    "allocation " +
                    (state === "on"
                      ? "on"
                      : state === "paused"
                        ? "paused"
                        : state === "error"
                          ? "write-error"
                          : unsupported
                            ? "is-unsupported"
                            : "")
                  }
                  onClick={() => handleCellClick(item, a)}
                  aria-pressed={state === "on"}
                  aria-label={
                    displayName(item.name, kind) +
                    " · " +
                    agentLabel(a) +
                    " · " +
                    stateLabel(state)
                  }
                  title={
                    state === "error"
                      ? findDiagnostic(snapshot, kind, item.name, a.id)
                      : stateLabel(state) +
                        (unsupported && !chosen
                          ? ""
                          : chosen
                            ? "，点击取消分配"
                            : "，点击分配给 " + agentLabel(a))
                  }
                >
                  <span className="sr-only">{stateLabel(state)}</span>
                  {unsupported ? (
                    <span className="unsupported">—</span>
                  ) : state === "on" ||
                    state === "paused" ||
                    state === "error" ? (
                    <Icon name={glyph} />
                  ) : null}
                </button>
              </td>
            );
          })}
        </tr>
      );
    });

  const listModeRows = (items: Resource[]) =>
    items.map((item) => {
      const onCount = Object.values(item.states).filter(
        (v) => v === "on",
      ).length;
      const errCount = Object.values(item.states).filter(
        (v) => v === "error",
      ).length;
      const compatibleCount = agents.filter(
        (a) => !(item.states[a.id] || "").startsWith("unsupported:"),
      ).length;
      return (
        <div
          key={item.name}
          data-checked={checked.has(item.name) || undefined}
          className={
            "list-mode-row " +
            (entry?.name === item.name ? "selected " : "") +
            (!item.enabled ? "is-paused" : "")
          }
          onClick={(event) => {
            if ((event.target as HTMLElement).closest("button, label, input"))
              return;
            select(item.name);
          }}
        >
          <div style={{ flex: 1, minWidth: 0 }}>{resourceRowInfo(item)}</div>
          <div className="list-mode-right">
            {hasConflictFor(item.name) ? (
              <button
                type="button"
                className="btn small"
                onClick={() =>
                  onDialog({ type: "import", kind, name: item.name })
                }
              >
                处理冲突
              </button>
            ) : null}
            {!item.enabled ? (
              <span className="sync-pill paused">已暂停</span>
            ) : errCount > 0 ? (
              <span className="sync-pill err">{errCount} 异常</span>
            ) : (
              <span className={"sync-pill " + (onCount > 0 ? "ok" : "")}>
                {onCount}/{compatibleCount} 已同步
              </span>
            )}
          </div>
        </div>
      );
    });

  const table = (
    <table
      className="matrix"
      style={{
        minWidth: `calc(var(--resource-column-width) + ${agents.length * 68}px)`,
      }}
    >
      <caption className="sr-only">资源与 Agent 配置分配矩阵</caption>
      <thead>
        <tr>
          <th scope="col">
            {kind === "mcp" ? (
              "服务名称"
            ) : (
              <div className="skill-select-heading">
                {checkbox("全选筛选结果", shown)}Skill
              </div>
            )}
          </th>
          {agents.map((a) => (
            <th scope="col" className="agent-col" key={a.id}>
              <Avatar agent={a} />
              <span className="agent-label" title={a.name}>
                {a.id === "claude"
                  ? "Claude"
                  : a.id === "agents"
                    ? "共享目录"
                    : a.name.replace(" CLI", "")}
              </span>
            </th>
          ))}
        </tr>
      </thead>
      {kind === "mcp" ? (
        <tbody>{resourceRows(shown)}</tbody>
      ) : (
        groups.map(([group, items]) => {
          return (
            <tbody key={group}>
              <tr className="group-row">
                <th scope="rowgroup" colSpan={agents.length + 1}>
                  <div className="skill-select-group">
                    {checkbox(`选择来源 ${group}`, items)}
                    <button
                      className="group-heading"
                      aria-expanded={!collapsed.has(group)}
                      onClick={() =>
                        setCollapsed((prev) => {
                          const next = new Set(prev);
                          next.has(group)
                            ? next.delete(group)
                            : next.add(group);
                          return next;
                        })
                      }
                    >
                      <Icon name={collapsed.has(group) ? "chevron" : "down"} />
                      <Icon
                        name={
                          group.includes("/") && !group.startsWith("/")
                            ? "branch"
                            : "folder"
                        }
                      />
                      <strong title={group}>
                        {shortPath(group, snapshot.home)}
                      </strong>
                      <span className="count">{items.length} 项</span>
                    </button>
                  </div>
                </th>
              </tr>
              {collapsed.has(group) ? null : resourceRows(items)}
            </tbody>
          );
        })
      )}
    </table>
  );

  const listView = (
    <div className="resource-list-view">
      {kind === "skills" ? (
        <>
          <div className="list-group-header">
            {checkbox("全选筛选结果", shown)}
            <span style={{ fontSize: 12.5, fontWeight: 600 }}>
              全选筛选结果
            </span>
          </div>
          {groups.map(([group, items]) => (
            <div key={group}>
              <div className="list-group-header">
                {checkbox(`选择来源 ${group}`, items)}
                <button
                  className="group-heading"
                  style={{ padding: 0 }}
                  aria-expanded={!collapsed.has(group)}
                  onClick={() =>
                    setCollapsed((prev) => {
                      const next = new Set(prev);
                      next.has(group) ? next.delete(group) : next.add(group);
                      return next;
                    })
                  }
                >
                  <Icon name={collapsed.has(group) ? "chevron" : "down"} />
                  <Icon
                    name={
                      group.includes("/") && !group.startsWith("/")
                        ? "branch"
                        : "folder"
                    }
                  />
                  <strong title={group}>
                    {shortPath(group, snapshot.home)}
                  </strong>
                  <span className="count">{items.length} 项</span>
                </button>
              </div>
              {collapsed.has(group) ? null : listModeRows(items)}
            </div>
          ))}
        </>
      ) : (
        listModeRows(shown)
      )}
    </div>
  );

  return (
    <>
      <header className="page-head">
        <div>
          <div className="heading-row">
            <h1>
              {filterAgent ? agentLabel(filterAgent) + " 的 " : ""}
              {kind === "mcp" ? "MCP 服务" : "Skills"}
            </h1>
            <span className="number-badge">
              {agentFilter
                ? entries.filter((item) => item.agents.includes(agentFilter))
                    .length
                : entries.length}
            </span>
          </div>
          <p className="subtitle">
            {kind === "mcp"
              ? "统一管理期望配置，实时对齐本机 Agent 落盘状态。"
              : "一次维护，在每个 Agent 中安全链接并复用你的工作方式。"}
          </p>
        </div>
        <div className="actions">
          <button
            className="btn"
            disabled={Boolean(busy) || !entries.length}
            onClick={() => onDialog({ type: "update", kind })}
          >
            <Icon name="refresh" />
            {kind === "skills" ? "更新全部" : "更新服务"}
          </button>
          <button
            data-add
            className="btn primary"
            disabled={Boolean(busy)}
            onClick={openAddMarket}
          >
            <Icon name="plus" />
            {kind === "mcp" ? "添加服务" : "添加 Skill"}
          </button>
        </div>
      </header>
      <div className="workspace">
        <section
          className="library"
          aria-label={kind === "mcp" ? "MCP 服务资源列表" : "Skills 资源列表"}
        >
          <div className="library-tools">
            <label className="search">
              <Icon name="search" />
              <input
                data-search
                autoCorrect="off"
                aria-label={kind === "mcp" ? "搜索 MCP 服务" : "搜索 Skills"}
                placeholder={
                  kind === "mcp" ? "搜索名称或描述…" : "搜索 Skills 或来源…"
                }
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              {query ? (
                <button
                  className="icon-button search-clear"
                  aria-label="清除搜索"
                  onClick={() => setQuery("")}
                >
                  <Icon name="close" />
                </button>
              ) : (
                <kbd>/</kbd>
              )}
            </label>
            <select
              className="filter"
              aria-label="筛选资源状态"
              value={status}
              onChange={(e) => setStatus(e.target.value)}
            >
              <option value="all">全部状态</option>
              <option value="enabled">已启用</option>
              <option value="paused">已暂停</option>
              <option value="error">写入未完成</option>
            </select>
            {!compact && entries.length > 0 ? (
              <div className="segmented" role="group" aria-label="视图模式">
                <button
                  type="button"
                  className={viewMode === "matrix" ? "active" : ""}
                  onClick={() => setPreferredView("matrix")}
                >
                  矩阵
                </button>
                <button
                  type="button"
                  className={viewMode === "list" ? "active" : ""}
                  onClick={() => setPreferredView("list")}
                >
                  列表
                </button>
              </div>
            ) : null}
          </div>
          <div className="library-context">
            <div className="context-summary">
              <span role="status">
                {shown.length} 项{kind === "mcp" ? "服务" : " Skills"}
                <span className="context-divider">·</span>
                {agents.length} 个可分配 Agent
              </span>
              {pausedCount > 0 && status !== "paused" ? (
                <button
                  className="status-pill amber"
                  onClick={() => setStatus("paused")}
                >
                  {pausedCount} 已暂停
                </button>
              ) : null}
              {errorCount > 0 && status !== "error" ? (
                <button
                  className="status-pill danger"
                  onClick={() => setStatus("error")}
                >
                  {errorCount} 需处理
                </button>
              ) : null}
            </div>
            <div className="context-actions">
              {filterAgent ? (
                <button className="filter-chip" onClick={onClearAgent}>
                  <Avatar agent={filterAgent} />
                  <span>仅看 {agentLabel(filterAgent)}</span>
                  <Icon name="close" />
                  <span className="sr-only">清除 Agent 筛选</span>
                </button>
              ) : null}
              {query || status !== "all" ? (
                <button
                  className="text-button"
                  onClick={() => {
                    setQuery("");
                    setStatus("all");
                  }}
                >
                  清除筛选
                </button>
              ) : null}
            </div>
          </div>
          {diagTarget && diagEntry ? (
            <div className="diag-inline" role="alert">
              <div className="diag-inline-copy">
                <strong>
                  {displayName(diagEntry.name, kind)} ·{" "}
                  {agentLabel(diagTarget.agent)} 写入未完成
                </strong>
                <p>
                  {findDiagnostic(
                    snapshot,
                    kind,
                    diagEntry.name,
                    diagTarget.agent.id,
                  )}
                </p>
              </div>
              <div className="diag-inline-actions">
                {onSync ? (
                  <button
                    type="button"
                    className="btn small primary"
                    disabled={Boolean(busy)}
                    onClick={() => {
                      onSync();
                      setDiagTarget(null);
                    }}
                  >
                    重试同步
                  </button>
                ) : null}
                {onRemoveAgent ? (
                  <button
                    type="button"
                    className="btn small danger"
                    disabled={Boolean(busy)}
                    onClick={() => {
                      onRemoveAgent(diagEntry, diagTarget.agent);
                      setDiagTarget(null);
                    }}
                  >
                    移除分配
                  </button>
                ) : null}
                <button
                  type="button"
                  className="btn small"
                  onClick={() => setDiagTarget(null)}
                >
                  关闭
                </button>
              </div>
            </div>
          ) : null}
          {kind === "skills" && checkedNames.length > 0 && (
            <SkillBatch
              names={checkedNames}
              snapshot={snapshot}
              busy={Boolean(busy)}
              run={onBatch}
              onClear={() => setChecked(new Set())}
              onResult={(result, title) => {
                const failed = new Set(
                  result.items
                    .filter((item) => item.status === "failed")
                    .map((item) => item.name),
                );
                setChecked(
                  (prev) =>
                    new Set([...prev].filter((name) => failed.has(name))),
                );
                const statusLabel = {
                  done: "完成",
                  skipped: "跳过",
                  failed: "失败",
                };
                const log = result.items
                  .map(
                    (item) =>
                      `${item.name} · ${statusLabel[item.status]}${item.message ? ` · ${item.message}` : ""}`,
                  )
                  .join("\n");
                onDialog({ type: "result", title, result: { ...result, log } });
              }}
            />
          )}
          <div className="list-scroll">
            {!entries.length ? (
              <div className="empty">
                <Icon name={kind === "mcp" ? "plug" : "skill"} />
                <h2>
                  {kind === "mcp"
                    ? "把常用工具放进 siu"
                    : "添加你的第一个 Skill"}
                </h2>
                <p>
                  {kind === "mcp"
                    ? "从在线市场安装、手动填写配置，或从本机已有 Agent 导入。"
                    : "从 skills.sh、GitHub 仓库或本地目录添加，按 Agent 复用工作流程。"}
                </p>
                <div className="empty-actions">
                  <button
                    className="btn primary"
                    onClick={() =>
                      onDialog({ type: "add", kind, tab: "market" })
                    }
                  >
                    <Icon name="compass" />
                    {kind === "mcp" ? "从在线市场添加" : "发现与添加 Skill"}
                  </button>
                  <button
                    className="btn"
                    onClick={() =>
                      onDialog({ type: "add", kind, tab: "manual" })
                    }
                  >
                    <Icon name="plus" />
                    {kind === "mcp" ? "手动填写配置" : "从仓库或本地导入"}
                  </button>
                </div>
              </div>
            ) : !shown.length ? (
              <div className="empty">
                <Icon name="search" />
                <h2>没有匹配的{kind === "mcp" ? "服务" : " Skill"}</h2>
                <p>试试其他关键词，或清除当前筛选。</p>
                <button
                  className="btn"
                  onClick={() => {
                    setQuery("");
                    setStatus("all");
                    if (agentFilter) onClearAgent();
                  }}
                >
                  清除筛选
                </button>
              </div>
            ) : viewMode === "matrix" ? (
              table
            ) : (
              listView
            )}
          </div>
          {viewMode === "matrix" && shown.length > 0 ? (
            <div className="list-footer">
              <span className="legend">
                <span className="legend-dot on" aria-hidden="true">
                  <Icon name="check" />
                </span>
                已同步
              </span>
              <span className="legend">
                <span className="legend-empty" aria-hidden="true" />
                未分配
              </span>
              <span className="legend amber">
                <span className="legend-dot paused" aria-hidden="true" />
                已暂停
              </span>
              <span className="legend red">
                <span className="legend-dot err" aria-hidden="true" />
                写入异常
              </span>
              <span className="footer-right">
                点击行查看详情 · 点击圆格单独增减 Agent
              </span>
            </div>
          ) : null}
        </section>
        {entry ? (
          <Inspector
            entry={entry}
            kind={kind}
            snapshot={snapshot}
            open={drawer}
            onClose={() => setDrawer(false)}
            onAllocation={onAllocation}
            onPause={onPause}
            onSync={onSync}
            onInspectError={(item, agent) => {
              setDrawer(false);
              setDiagTarget({ entryName: item.name, agent });
            }}
            showAllocationControls={viewMode === "list"}
            onDialog={(dialog) => {
              setDrawer(false);
              onDialog(dialog);
            }}
            busy={busy}
            notify={notify}
          />
        ) : null}
      </div>
    </>
  );
}
