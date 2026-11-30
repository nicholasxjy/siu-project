import { useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import { Icon } from "../icons";
import type { SkillEntry } from "../types";

interface SkillVersion {
  version?: string;
  hash: string;
}

type VersionResult = SkillVersion | Error | null;

// GitHub checks download the recorded ref. Reuse recent and in-flight checks
// when the user moves between details, while allowing an explicit refresh.
const recentChecks = new Map<
  string,
  { at: number; value: Promise<SkillVersion> }
>();
function latestVersion(name: string, cacheKey: string, refresh: boolean) {
  const now = Date.now();
  for (const [key, item] of recentChecks) {
    if (now - item.at >= 60_000) recentChecks.delete(key);
  }
  const cached = recentChecks.get(cacheKey);
  if (cached && !refresh) return cached.value;
  const value = api.request<SkillVersion>("skill_version", {
    name,
    latest: true,
  });
  if (cacheKey) {
    recentChecks.set(cacheKey, { at: now, value });
    void value.catch(() => {
      if (recentChecks.get(cacheKey)?.value === value)
        recentChecks.delete(cacheKey);
    });
  }
  return value;
}

function VersionValue({
  result,
  pending,
}: {
  result: VersionResult;
  pending: string;
}) {
  if (!result) return <span className="quiet">{pending}</span>;
  if (result instanceof Error)
    return <span title={result.message}>读取失败</span>;
  return (
    <code title={`内容指纹 ${result.hash}`}>
      {result.version || `修订 ${result.hash.slice(0, 8)}`}
    </code>
  );
}

export function SkillVersions({
  entry,
  libraryRoot,
}: {
  entry: SkillEntry;
  libraryRoot: string;
}) {
  const identity = JSON.stringify([
    libraryRoot,
    entry.name,
    entry.hash,
    entry.updated,
    entry.source,
  ]);
  return (
    <VersionComparison
      key={identity}
      name={entry.name}
      hasSource={Boolean(entry.source)}
      cacheKey={entry.source?.kind === "github" ? identity : ""}
    />
  );
}

function VersionComparison({
  name,
  hasSource,
  cacheKey,
}: {
  name: string;
  hasSource: boolean;
  cacheKey: string;
}) {
  const [current, setCurrent] = useState<VersionResult>(null);
  const [latest, setLatest] = useState<VersionResult>(null);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    let active = true;
    const receive = (
      request: Promise<SkillVersion>,
      save: (result: VersionResult) => void,
    ) => {
      void request.then(
        (value) => {
          if (active) save(value);
        },
        (error) => {
          if (active) save(new Error(errorMessage(error)));
        },
      );
    };
    receive(api.request<SkillVersion>("skill_version", { name }), setCurrent);
    const timer = hasSource
      ? setTimeout(
          () => {
            receive(latestVersion(name, cacheKey, revision > 0), setLatest);
          },
          cacheKey && !revision ? 300 : 0,
        )
      : undefined;
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [name, hasSource, cacheKey, revision]);

  const canUpdate =
    current &&
    !(current instanceof Error) &&
    latest &&
    !(latest instanceof Error) &&
    current.hash !== latest.hash;
  const recheck = () => {
    setCurrent(null);
    setLatest(null);
    setRevision((value) => value + 1);
  };
  return (
    <div className="skill-versions">
      <dl aria-label="Skill 版本" aria-live="polite">
        <div>
          <dt>当前版本</dt>
          <dd>
            <VersionValue result={current} pending="读取中…" />
          </dd>
        </div>
        <div>
          <dt>最新版本</dt>
          <dd>
            {hasSource ? (
              <VersionValue result={latest} pending="检查中…" />
            ) : (
              <span className="quiet">未记录来源</span>
            )}
            {canUpdate ? (
              <span
                className="version-tip"
                title="来源内容有变化，可通过右上角的更新按钮获取。"
              >
                可更新
              </span>
            ) : null}
          </dd>
        </div>
      </dl>
      {hasSource || current instanceof Error ? (
        <button
          type="button"
          className="icon-button"
          onClick={recheck}
          disabled={!current || (hasSource && !latest)}
          aria-label="重新检查版本"
          title="重新检查版本"
        >
          <Icon name="refresh" />
        </button>
      ) : null}
    </div>
  );
}
