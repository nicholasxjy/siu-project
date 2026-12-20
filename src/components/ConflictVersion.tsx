import type { ResourceConflict, Snapshot } from "../types";
import { agentLabel } from "../utils";

interface Candidate {
  id: string;
  label: string;
  summary: string;
  version?: string;
  latest: boolean;
}

export function conflictVersions(
  snapshot: Snapshot,
  items: ResourceConflict[],
) {
  const first = items[0];
  const managed = snapshot[first.kind].find((e) => e.name === first.name);
  const label = (id: string) => {
    const agent = snapshot.agents.find((a) => a.id === id);
    return agent ? agentLabel(agent) : id;
  };
  const versions: Candidate[] = items.map((c) => ({
    id: c.agent,
    label: label(c.agent),
    summary: c.localSummary || "本机副本",
    version: c.localVersion,
    latest: c.latestCandidate === c.agent,
  }));
  if (managed) {
    versions.unshift({
      id: "library",
      label: "Siu 资源库",
      summary: first.librarySummary || "当前受管版本",
      version: first.libraryVersion,
      latest: first.latestCandidate === "library",
    });
  }
  return { managed, versions, label };
}

export function ConflictVersion({
  candidate,
  described = false,
}: {
  candidate: Candidate;
  described?: boolean;
}) {
  const { id, label, version, latest, summary } = candidate;
  return (
    <span className="conflict-version">
      <span className="conflict-version-head">
        <strong>{label}</strong>
        <span
          className="conflict-version-number"
          id={described ? "import-version-" + id : undefined}
        >
          {version ? `版本 ${version}` : "版本未知"}
          {version && latest ? (
            <span className="pill accent">本组最新</span>
          ) : null}
        </span>
      </span>
      <span
        className="conflict-version-summary"
        id={described ? "import-summary-" + id : undefined}
      >
        {summary}
      </span>
    </span>
  );
}
