import {
  lazy,
  Suspense,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../api";
import { Avatar, Icon } from "../icons";
import type {
  AgentInstruction,
  Mutate,
  MutationResult,
  Snapshot,
} from "../types";
import { agentLabel, shortPath } from "../utils";
import { Modal, Note } from "./Modal";

const SkillPreview = lazy(() => import("./SkillPreview"));

interface EditorState {
  id: string;
  mode: "create" | "edit";
  content: string;
  original: string;
  revision?: string;
  loading: boolean;
  loadError: string;
  saveError: string;
}

const statusMeta: Record<
  AgentInstruction["status"],
  { label: string; className: string }
> = {
  available: { label: "已启用", className: "status-pill available" },
  disabled: { label: "已停用", className: "status-pill amber" },
  missing: { label: "未创建", className: "status-pill neutral" },
  unavailable: { label: "不可用", className: "status-pill danger" },
};

function parentDir(filePath: string) {
  const slash = Math.max(filePath.lastIndexOf("/"), filePath.lastIndexOf("\\"));
  return slash > 0 ? filePath.slice(0, slash) : filePath;
}

export function AgentInstructions({
  snapshot,
  busy,
  mutate,
  onDone,
  onRefresh,
  agentFilter = "",
  onClearAgent,
  notify,
}: {
  snapshot: Snapshot;
  busy: string;
  mutate: Mutate;
  onDone?: (result: MutationResult, title?: string) => void;
  onRefresh: () => void;
  agentFilter?: string;
  onClearAgent?: () => void;
  notify?: (message: string) => void;
}) {
  const allItems = snapshot.instructions ?? [];
  const items = useMemo(
    () =>
      agentFilter
        ? allItems.filter((item) => item.agent === agentFilter)
        : allItems,
    [allItems, agentFilter],
  );
  const [selectedId, setSelectedId] = useState(() => items[0]?.id || "");
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [viewMode, setViewMode] = useState<"edit" | "preview">("edit");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [deleting, setDeleting] = useState<AgentInstruction | null>(null);
  const [deleteError, setDeleteError] = useState("");
  const [pending, setPending] = useState(false);
  const [compact, setCompact] = useState(
    () => matchMedia("(max-width: 900px)").matches,
  );

  useEffect(() => {
    const media = matchMedia("(max-width: 900px)");
    const update = () => setCompact(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);

  const loadId = useRef(0);
  const formId = useId();
  const textareaId = useId();

  const resolveAgent = (id: string) =>
    snapshot.agents.find((a) => a.id === id) ?? { id, name: id };

  const working = Boolean(busy) || pending;
  const activeItem = items.find((x) => x.id === selectedId) || items[0] || null;
  const filterAgent = agentFilter
    ? snapshot.agents.find((a) => a.id === agentFilter)
    : undefined;

  const loadContent = async (item: AgentInstruction) => {
    const req = ++loadId.current;
    if (item.status === "missing") {
      setEditor({
        id: item.id,
        mode: "create",
        content: "",
        original: "",
        loading: false,
        loadError: "",
        saveError: "",
      });
      return;
    }
    if (item.status === "unavailable") {
      setEditor(null);
      return;
    }
    setEditor({
      id: item.id,
      mode: "edit",
      content: "",
      original: "",
      revision: "",
      loading: true,
      loadError: "",
      saveError: "",
    });
    try {
      const data = await api.request<{ content: string; revision: string }>(
        "instruction_content",
        { id: item.id },
      );
      if (req !== loadId.current) return;
      setEditor({
        id: item.id,
        mode: "edit",
        content: data.content,
        original: data.content,
        revision: data.revision,
        loading: false,
        loadError: "",
        saveError: "",
      });
    } catch (e) {
      if (req !== loadId.current) return;
      setEditor((prev) =>
        prev && prev.id === item.id
          ? { ...prev, loading: false, loadError: errorMessage(e) }
          : prev,
      );
    }
  };

  useEffect(() => {
    if (!activeItem) {
      setEditor(null);
      return;
    }
    if (selectedId !== activeItem.id) {
      setSelectedId(activeItem.id);
    }
    void loadContent(activeItem);
  }, [activeItem?.id, activeItem?.status]);

  const selectItem = (item: AgentInstruction) => {
    setSelectedId(item.id);
    setViewMode("edit");
    if (compact) setDrawerOpen(true);
  };

  const closeDelete = () => {
    if (working) return;
    setDeleting(null);
    setDeleteError("");
  };

  const submitSave = async (event: FormEvent) => {
    event.preventDefault();
    if (!activeItem || !editor || editor.loading || editor.loadError || working)
      return;
    setPending(true);
    setEditor((prev) => (prev ? { ...prev, saveError: "" } : prev));
    const agent = resolveAgent(activeItem.agent);
    const label =
      (editor.mode === "create" ? "添加 " : "保存 ") +
      agent.name +
      " " +
      activeItem.name;
    const params: Record<string, unknown> =
      editor.mode === "edit"
        ? {
            id: activeItem.id,
            content: editor.content,
            revision: editor.revision,
          }
        : {
            id: activeItem.id,
            content: editor.content,
          };
    try {
      const res = await mutate("save_instruction", params, label);
      onDone?.(res, label);
      const updated = res.snapshot.instructions?.find(
        (x) => x.id === activeItem.id,
      );
      if (updated && updated.status !== "missing") {
        void loadContent(updated);
      }
    } catch (e) {
      setEditor((prev) =>
        prev ? { ...prev, saveError: errorMessage(e) } : prev,
      );
    } finally {
      setPending(false);
    }
  };

  const confirmDelete = async () => {
    if (!deleting || working) return;
    setPending(true);
    setDeleteError("");
    const agent = resolveAgent(deleting.agent);
    const label = "删除 " + agent.name + " " + deleting.name;
    try {
      const res = await mutate(
        "delete_instruction",
        { id: deleting.id },
        label,
      );
      setDeleting(null);
      setDrawerOpen(false);
      onDone?.(res, label);
    } catch (e) {
      setDeleteError(errorMessage(e));
    } finally {
      setPending(false);
    }
  };

  const toggleEnabled = async (item: AgentInstruction, enabled: boolean) => {
    if (working) return;
    setPending(true);
    const agent = resolveAgent(item.agent);
    const label = (enabled ? "启用 " : "停用 ") + agent.name + " " + item.name;
    try {
      const res = await mutate(
        "set_instruction_enabled",
        { id: item.id, enabled },
        label,
      );
      onDone?.(res, label);
    } catch {
      /* A persistent error banner contains the details. */
    } finally {
      setPending(false);
    }
  };

  const openDir = (filePath: string) => {
    const dir = parentDir(filePath);
    void api.openPath(dir).catch((e) => notify?.(errorMessage(e)));
  };

  const deletingAgent = deleting ? resolveAgent(deleting.agent) : null;
  const activeAgent = activeItem ? resolveAgent(activeItem.agent) : null;
  const dirty = Boolean(
    editor &&
    !editor.loading &&
    !editor.loadError &&
    editor.content !== editor.original,
  );

  const editorPane =
    activeItem && activeAgent ? (
      <div className="instruction-editor-pane">
        {activeItem.status === "unavailable" ? (
          <div className="empty">
            <Icon name="warning" />
            <h2>无法读取 {activeItem.name}</h2>
            <p>
              {activeItem.issue || "该路径当前不可用，请检查本机文件状态。"}
            </p>
            <code className="instruction-modal-path">{activeItem.path}</code>
            <button
              type="button"
              className="btn"
              onClick={() => openDir(activeItem.path)}
            >
              <Icon name="folder" />
              打开所在目录
            </button>
          </div>
        ) : (
          <>
            <div className="editor-toolbar">
              <div className="editor-toolbar-meta">
                <div className="editor-toolbar-title">
                  <span>{activeAgent.name}</span>
                  <code className="instruction-file">{activeItem.name}</code>
                  <span className={statusMeta[activeItem.status].className}>
                    {statusMeta[activeItem.status].label}
                  </span>
                  {dirty ? (
                    <span className="status-pill amber">未保存修改</span>
                  ) : null}
                </div>
                <div className="editor-toolbar-path">{activeItem.path}</div>
              </div>
              <div className="editor-toolbar-actions">
                <div className="segmented" role="group" aria-label="编辑模式">
                  <button
                    type="button"
                    className={viewMode === "edit" ? "active" : ""}
                    onClick={() => setViewMode("edit")}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className={viewMode === "preview" ? "active" : ""}
                    onClick={() => setViewMode("preview")}
                  >
                    预览
                  </button>
                </div>
                {activeItem.status === "available" ||
                activeItem.status === "disabled" ? (
                  <>
                    <button
                      type="button"
                      className="btn small"
                      disabled={working}
                      aria-label={
                        (activeItem.status === "disabled" ? "启用 " : "停用 ") +
                        activeAgent.name +
                        " " +
                        activeItem.name
                      }
                      onClick={() =>
                        void toggleEnabled(
                          activeItem,
                          activeItem.status === "disabled",
                        )
                      }
                    >
                      <Icon
                        name={
                          activeItem.status === "disabled" ? "play" : "pause"
                        }
                      />
                      {activeItem.status === "disabled" ? "启用" : "停用"}
                    </button>
                    <button
                      type="button"
                      className="btn danger small"
                      disabled={working}
                      aria-label={
                        "删除 " + activeAgent.name + " " + activeItem.name
                      }
                      onClick={() => {
                        if (working) return;
                        setDeleteError("");
                        setDeleting(activeItem);
                      }}
                    >
                      <Icon name="trash" />
                      删除
                    </button>
                  </>
                ) : null}
                <button
                  type="submit"
                  form={formId}
                  className="btn primary small"
                  disabled={
                    working ||
                    !editor ||
                    editor.loading ||
                    Boolean(editor.loadError)
                  }
                >
                  <Icon name={pending ? "spinner" : "check"} />
                  {pending
                    ? "正在保存…"
                    : activeItem.status === "missing"
                      ? "创建并保存"
                      : "保存"}
                </button>
              </div>
            </div>

            {!editor || editor.loading ? (
              <div
                className="inline-loading"
                style={{ padding: 24 }}
                role="status"
              >
                <Icon name="spinner" />
                正在读取文件内容…
              </div>
            ) : editor.loadError ? (
              <div style={{ padding: 24 }}>
                <div className="form-error" role="alert">
                  {editor.loadError}
                </div>
                <button
                  type="button"
                  className="btn small"
                  style={{ marginTop: 12 }}
                  disabled={working}
                  onClick={() => void loadContent(activeItem)}
                >
                  <Icon name="refresh" />
                  重新读取
                </button>
              </div>
            ) : (
              <form
                id={formId}
                className="editor-form"
                onSubmit={(e) => void submitSave(e)}
              >
                {viewMode === "edit" ? (
                  <textarea
                    id={textareaId}
                    aria-label="Markdown"
                    className="editor-textarea"
                    disabled={working}
                    value={editor.content}
                    onChange={(e) =>
                      setEditor((prev) =>
                        prev ? { ...prev, content: e.target.value } : prev,
                      )
                    }
                    autoCorrect="off"
                    spellCheck={false}
                    placeholder="输入 Markdown 指令内容…"
                  />
                ) : (
                  <div className="editor-preview">
                    <Suspense
                      fallback={
                        <div className="inline-loading">正在渲染预览…</div>
                      }
                    >
                      <SkillPreview
                        content={editor.content || "（内容为空）"}
                        notify={(msg) => notify?.(msg)}
                      />
                    </Suspense>
                  </div>
                )}
                {editor.saveError ? (
                  <div className="editor-status-bar">
                    <div
                      className="form-error"
                      role="alert"
                      style={{ margin: 0 }}
                    >
                      {editor.saveError}
                    </div>
                  </div>
                ) : null}
              </form>
            )}
          </>
        )}
      </div>
    ) : null;

  return (
    <>
      <header className="page-head">
        <div>
          <div className="heading-row">
            <h1>
              {filterAgent ? agentLabel(filterAgent) + " · " : ""}指令文件
            </h1>
            <span className="number-badge">{items.length}</span>
          </div>
          <p className="subtitle">
            管理各 Agent 的用户级 AGENTS.md / CLAUDE.md；支持实时编辑、Markdown
            预览与无损停用。
          </p>
        </div>
        <div className="actions">
          {filterAgent && onClearAgent ? (
            <button type="button" className="btn" onClick={onClearAgent}>
              <Icon name="close" />
              显示全部 Agent
            </button>
          ) : null}
          <button
            type="button"
            className="btn"
            disabled={working}
            onClick={onRefresh}
          >
            <Icon name="refresh" />
            重新扫描
          </button>
        </div>
      </header>

      {items.length ? (
        <div className="instructions-split">
          <div className="instruction-list-pane">
            <ul
              className="instruction-list-items"
              aria-label="用户级指令文件列表"
            >
              {items.map((item) => {
                const agent = resolveAgent(item.agent);
                const status = statusMeta[item.status];
                const isSelected = activeItem?.id === item.id;
                return (
                  <li key={item.id}>
                    <button
                      type="button"
                      className={
                        "instruction-item" +
                        (isSelected ? " active" : "") +
                        (item.status === "disabled" ? " is-disabled" : "")
                      }
                      aria-current={isSelected ? "true" : undefined}
                      onClick={() => selectItem(item)}
                    >
                      <Avatar agent={agent} />
                      <div className="instruction-info">
                        <div className="instruction-meta">
                          <span className="instruction-agent">
                            {agent.name}
                          </span>
                          <code className="instruction-file">{item.name}</code>
                          <span className={status.className}>
                            {status.label}
                          </span>
                        </div>
                        <p className="instruction-path">
                          {shortPath(item.path, snapshot.home)}
                        </p>
                        {item.status === "unavailable" && item.issue ? (
                          <p className="instruction-issue">{item.issue}</p>
                        ) : null}
                      </div>
                    </button>
                  </li>
                );
              })}
            </ul>
          </div>
          {compact ? null : editorPane}
        </div>
      ) : (
        <div className="page-scroll">
          <div className="empty">
            <Icon name="file" />
            <h2>暂无可管理的指令文件</h2>
            <p>
              未检测到支持用户级 Markdown 指令文件的本机 Agent。
              <br />
              安装并运行 Agent 后，点击「重新扫描」查看。
            </p>
          </div>
        </div>
      )}

      {compact && drawerOpen && activeItem && activeAgent ? (
        <Modal
          title={`${activeAgent.name} · ${activeItem.name}`}
          onClose={() => !working && setDrawerOpen(false)}
          busy={working}
          large
        >
          {editorPane}
        </Modal>
      ) : null}

      {deleting && deletingAgent ? (
        <Modal
          title={"删除 " + deleting.name + "？"}
          subtitle={
            deletingAgent.name +
            " · 用户级指令文件" +
            (deleting.status === "disabled" ? "（已停用）" : "")
          }
          busy={working}
          onClose={closeDelete}
          footer={
            <>
              <button
                type="button"
                className="btn"
                disabled={working}
                onClick={closeDelete}
              >
                取消
              </button>
              <button
                type="button"
                className="btn danger"
                disabled={working}
                onClick={() => void confirmDelete()}
              >
                <Icon name={pending ? "spinner" : "trash"} />
                {pending ? "正在删除…" : "确认删除"}
              </button>
            </>
          }
        >
          <Note warning>将永久删除以下本机文件，此操作无法撤销。</Note>
          <div className="instruction-delete-path">
            <Icon name="file" />
            <code>{deleting.path}</code>
          </div>
          {deleteError ? (
            <div className="form-error" role="alert">
              {deleteError}
            </div>
          ) : null}
        </Modal>
      ) : null}
    </>
  );
}
