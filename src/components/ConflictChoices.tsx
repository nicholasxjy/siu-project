import type { ConflictAction, ResourceConflict, Snapshot } from "../types";
import { agentLabel } from "../utils";

export function ConflictChoices({
  conflicts,
  snapshot,
  choices,
  onChange,
  disabled,
  source,
}: {
  conflicts: ResourceConflict[];
  snapshot: Snapshot;
  choices: Record<string, ConflictAction>;
  onChange: (choices: Record<string, ConflictAction>) => void;
  disabled: boolean;
  source: string;
}) {
  if (!conflicts.length) return null;
  return (
    <section className="conflict-choices" aria-label="处理同名冲突">
      <div className="section-title">
        Agent 中的同名冲突<span>{conflicts.length} 项</span>
      </div>
      {conflicts.map((item) => {
        const agent = snapshot.agents.find((a) => a.id === item.agent);
        const label = agent ? agentLabel(agent) : item.agent;
        return (
          <label key={item.digest} className="conflict-row">
            <span>
              <strong>{item.name}</strong>
              <small>
                {item.kind === "skills" ? "Skill" : "MCP"} · {label}
              </small>
            </span>
            <select
              disabled={disabled}
              value={choices[item.digest] || ""}
              onChange={(e) =>
                onChange({
                  ...choices,
                  [item.digest]: e.target.value as ConflictAction,
                })
              }
            >
              <option value="" disabled>
                请选择处理方式
              </option>
              <option value="keep">保留本机项，不分配</option>
              <option value="replace">用{source}替换</option>
              <option value="delete">删除本机项，不分配</option>
            </select>
          </label>
        );
      })}
      <p>
        替换或删除前会备份到资源库的 backups/conflicts 目录。删除只移除该 Agent
        的未托管项，保留资源库中的版本。
      </p>
    </section>
  );
}
