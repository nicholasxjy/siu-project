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
  const options: { action: ConflictAction; label: string }[] = [
    { action: "keep", label: "保留本机" },
    { action: "replace", label: `用${source}替换` },
    { action: "delete", label: "删除本机" },
  ];
  return (
    <section className="conflict-choices" aria-label="处理同名冲突">
      <div className="section-title">
        Agent 中的同名冲突<span>{conflicts.length} 项</span>
      </div>
      {conflicts.map((item) => {
        const agent = snapshot.agents.find((a) => a.id === item.agent);
        const label = agent ? agentLabel(agent) : item.agent;
        const selected = choices[item.digest];
        return (
          <div key={item.digest} className="conflict-card-row">
            <div className="conflict-card-head">
              <div>
                <strong>{item.name}</strong>{" "}
                <small style={{ color: "var(--secondary)" }}>
                  {item.kind === "skills" ? "Skill" : "MCP"} · {label}
                  {item.localVersion ? ` · 版本 ${item.localVersion}` : null}
                </small>
              </div>
              <div
                className="conflict-radio-group"
                role="radiogroup"
                aria-label={`${item.name} · ${label}`}
              >
                {options.map((opt) => (
                  <button
                    key={opt.action}
                    type="button"
                    role="radio"
                    data-action={opt.action}
                    aria-checked={selected === opt.action}
                    disabled={disabled}
                    onClick={() =>
                      onChange({
                        ...choices,
                        [item.digest]: opt.action,
                      })
                    }
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
            </div>
            {item.localSummary ? (
              <div className="conflict-card-summary">
                本机副本：{item.localSummary}
              </div>
            ) : null}
          </div>
        );
      })}
      <p>
        替换或删除前会备份到资源库的 backups/conflicts
        目录。保留或删除本机项时均不会将该 Agent 纳入新分配。
      </p>
    </section>
  );
}
