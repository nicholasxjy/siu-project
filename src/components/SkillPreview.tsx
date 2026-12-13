import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { api, errorMessage } from "../api";
import { Note } from "./Modal";

const previewLimit = 60_000;

// Only fold a closed YAML header with a mapping key. A document can also
// start with a Markdown horizontal rule.
function splitHeader(text: string) {
  const match = /^\uFEFF?---[ \t]*\r?\n([\s\S]*?)\n---[ \t]*(?:\r?\n|$)/.exec(
    text,
  );
  if (!match || !/^[\w-]+:(?:\s|$)/m.test(match[1])) return { body: text };
  return { header: match[1].trimEnd(), body: text.slice(match[0].length) };
}

export default function SkillPreview({
  content,
  notify,
}: {
  content: string;
  notify: (message: string) => void;
}) {
  const { header, body } = splitHeader(content.slice(0, previewLimit));
  return (
    <>
      <article className="skill-doc">
        <ReactMarkdown
          remarkPlugins={[remarkGfm]}
          skipHtml
          disallowedElements={["img"]}
          components={{
            table: ({ children }) => (
              <div className="skill-table">
                <table>{children}</table>
              </div>
            ),
            a: ({ href, children }) => (
              <a
                href={href}
                onClick={(e) => {
                  e.preventDefault();
                  if (href)
                    void api
                      .openURL(href)
                      .catch((error) => notify(errorMessage(error)));
                }}
              >
                {children}
              </a>
            ),
          }}
        >
          {body}
        </ReactMarkdown>
        {header && (
          <details open={!body.trim()}>
            <summary>Skill 元数据</summary>
            <pre>
              <code>{header}</code>
            </pre>
          </details>
        )}
      </article>
      {content.length > previewLimit && (
        <Note>内容较长，仅预览前 60,000 个字符。可打开源文件查看全部。</Note>
      )}
    </>
  );
}
