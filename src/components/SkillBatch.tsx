import { useMemo, useState } from "react";
import { errorMessage } from "../api";
import type {
  RunSkillBatch,
  SkillBatchAction,
  SkillBatchResult,
  Snapshot,
} from "../types";
import { Targets } from "./Forms";
import { Modal } from "./Modal";

const actions = {
  assign: "分配给 Agent",
  unassign: "取消分配",
  pause: "暂停",
  resume: "恢复",
  update: "更新",
  delete: "删除",
} as const satisfies Record<SkillBatchAction, string>;

type Confirmation = {
  action: "assign" | "unassign" | "delete";
  names: string[];
};

export function SelectionCheckbox({
  label,
  count,
  total,
  disabled,
  onChange,
}: {
  label: string;
  count: number;
  total: number;
  disabled: boolean;
  onChange: () => void;
}) {
  return (
    <label className="skill-check" title={label}>
      <input
        type="checkbox"
        aria-label={label}
        checked={count === total}
        ref={(node) => {
          if (node) node.indeterminate = count > 0 && count < total;
        }}
        disabled={disabled}
        onChange={onChange}
      />
    </label>
  );
}

export function SkillBatch({
  names,
  snapshot,
  busy,
  run,
  onClear,
  onResult,
}: {
  names: string[];
  snapshot: Snapshot;
  busy: boolean;
  run: RunSkillBatch;
  onClear: () => void;
  onResult: (result: SkillBatchResult, title: string) => void;
}) {
  const [confirm, setConfirm] = useState<Confirmation | null>(null);
  const [targets, setTargets] = useState<string[]>([]);
  const [error, setError] = useState("");
  const execute = async (
    action: SkillBatchAction,
    selected: string[],
    agents?: string[],
  ) => {
    setError("");
    try {
      const result = await run(action, selected, agents);
      setConfirm(null);
      onResult(result, `${actions[action]} · ${selected.length} 项 Skills`);
    } catch (e) {
      setError(errorMessage(e));
    }
  };
  const choose = (action: SkillBatchAction) => {
    if (action === "assign" || action === "unassign" || action === "delete") {
      setTargets([]);
      setError("");
      setConfirm({ action, names });
    } else {
      void execute(action, names);
    }
  };
  const removing = confirm?.action === "delete";
  const assignedIds = useMemo(() => {
    if (confirm?.action !== "unassign") return undefined;
    const selected = new Set(confirm.names);
    return new Set(
      snapshot.skills
        .filter((skill) => selected.has(skill.name))
        .flatMap((skill) => skill.agents),
    );
  }, [confirm, snapshot.skills]);
  return (
    <>
      <div className="skill-batch" role="group" aria-label="批量操作">
        <span className="batch-count" role="status">
          已选 {names.length} 项
        </span>
        <div className="batch-buttons">
          {(Object.keys(actions) as SkillBatchAction[]).map((action) => (
            <button
              key={action}
              className={
                action === "delete" ? "text-button batch-delete" : "text-button"
              }
              disabled={busy}
              onClick={() => choose(action)}
            >
              {actions[action]}
            </button>
          ))}
        </div>
        <button
          className="text-button batch-clear"
          disabled={busy}
          onClick={onClear}
        >
          清除选择
        </button>
      </div>
      {confirm && (
        <Modal
          title={
            removing
              ? `删除 ${confirm.names.length} 项 Skills？`
              : `${actions[confirm.action]} · ${confirm.names.length} 项 Skills`
          }
          subtitle={
            removing
              ? "将从资源库移除下列 Skills，并撤回对应的 Agent 分配。"
              : "只更改勾选的 Agent，保留其他分配和每项 Skill 的暂停状态。"
          }
          busy={busy}
          onClose={() => setConfirm(null)}
          footer={
            <>
              <button
                className="btn"
                disabled={busy}
                onClick={() => setConfirm(null)}
              >
                取消
              </button>
              <button
                className={"btn " + (removing ? "danger" : "primary")}
                disabled={busy || (!removing && !targets.length)}
                onClick={() =>
                  void execute(
                    confirm.action,
                    confirm.names,
                    removing ? undefined : targets,
                  )
                }
              >
                {busy ? "正在处理…" : `确认${actions[confirm.action]}`}
              </button>
            </>
          }
        >
          {removing ? (
            <div className="impact-row">
              {confirm.names.map((name) => (
                <span className="pill" key={name}>
                  {name}
                </span>
              ))}
            </div>
          ) : (
            <Targets
              snapshot={snapshot}
              kind="skills"
              assignedIds={assignedIds}
              title="目标 Agent"
              selected={targets}
              onChange={setTargets}
              disabled={busy}
            />
          )}
          {error && (
            <div className="form-error" role="alert">
              {error}
            </div>
          )}
        </Modal>
      )}
    </>
  );
}
