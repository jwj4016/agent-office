import {ExternalLink} from 'lucide-react';
import {createElement, memo, useState, type MouseEvent, type ReactNode} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import ReactMarkdown, {type Components} from 'react-markdown';
import remarkGfm from 'remark-gfm';
import {api} from '../api';
import {Button, ErrorBox, Tabs, useAction, useToast} from '../ui';
import './markdown.css';
import markdownStyles from './markdown.css?inline';

// Rendering a very long document blocks the window; it opens as plain text.
const maxRenderedLength = 300_000;

const openable = (href?: string) => !!href && /^(https?:|mailto:)/i.test(href);

type HastNode = { type: string; value?: string; tagName?: string; properties?: object; children?: HastNode[] };

// keepLineBreaks turns <br> into a real line break. It is the one piece of
// HTML worth honouring: Markdown tables have no other way to break a line.
// All other HTML in a document stays visible as text and never runs.
function keepLineBreaks() {
    const walk = (node: HastNode) => {
        for (const child of node.children ?? []) {
            if (child.type === 'raw' && /^<br\s*\/?>$/i.test(child.value ?? '')) {
                child.type = 'element';
                child.tagName = 'br';
                child.properties = {};
                child.children = [];
                delete child.value;
            } else {
                walk(child);
            }
        }
    };
    return walk;
}

const remarkPlugins = [remarkGfm];
const rehypePlugins = [keepLineBreaks];

// Headings sit one level below the screen's own title.
const heading = (level: number) => function Heading({children}: { children?: ReactNode }) {
    return createElement(`h${Math.min(level + 1, 6)}`, {className: `md-h${level}`}, children);
};

const shared: Components = {
    h1: heading(1), h2: heading(2), h3: heading(3), h4: heading(4), h5: heading(5), h6: heading(6),
    // Pictures are not fetched: a document must not reach the network
    // just by being read, and local paths mean nothing here.
    img: ({alt}) => <span className="md-image">이미지: {alt || '설명 없음'}</span>,
    table: ({children}) => <div className="md-table" role="region" aria-label="표" tabIndex={0}><table>{children}</table></div>,
    pre: ({children}) => <pre tabIndex={0}>{children}</pre>,
};

// In the app a link must not replace the app's own page.
function AppLink({href, children}: { href?: string; children?: ReactNode }) {
    if (!openable(href)) return <span>{children}</span>;
    const open = (e: MouseEvent) => {
        e.preventDefault();
        api.openExternal(href!);
    };
    return <a href={href} title={href} onClick={open}>{children}</a>;
}

const inApp: Components = {...shared, a: AppLink};

// Markdown shows a document's Markdown as formatted text. It is memoized
// because the screens holding it reload on every event of the service.
export const Markdown = memo(function Markdown({content}: { content: string }) {
    return (
        <div className="markdown">
            <ReactMarkdown remarkPlugins={remarkPlugins} rehypePlugins={rehypePlugins} components={inApp}>{content}</ReactMarkdown>
        </div>
    );
});

// A page of its own has no app to open links through.
function PageLink({href, children}: { href?: string; children?: ReactNode }) {
    if (!openable(href)) return <span>{children}</span>;
    return <a href={href} target="_blank" rel="noopener noreferrer">{children}</a>;
}

const onPage: Components = {...shared, a: PageLink};

const themeTokens = ['--bg', '--surface', '--surface-2', '--border', '--border-strong', '--text', '--text-2', '--primary', '--focus', '--font', '--mono'];

// currentTheme copies the app's colours, so the page matches the theme in use.
export function currentTheme() {
    const style = getComputedStyle(document.documentElement);
    return themeTokens.map((name) => `${name}: ${style.getPropertyValue(name).trim()};`).join(' ');
}

const escapeHTML = (s: string) => s.replace(/[&<>"]/g, (c) => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[c]!));

// standalonePage is a complete page for a document. The policy forbids
// scripts and every network request, whatever the document contains.
export function standalonePage({title, content, truncated, theme}: { title: string; content: string; truncated?: boolean; theme: string }) {
    const body = renderToStaticMarkup(
        <div className="markdown">
            <ReactMarkdown remarkPlugins={remarkPlugins} rehypePlugins={rehypePlugins} components={onPage}>{content}</ReactMarkdown>
        </div>,
    );
    const note = truncated ? '<p class="page-note">문서가 길어 앞부분만 보여 줍니다.</p>' : '';
    return `<!doctype html>
<html lang="ko">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>${escapeHTML(title)}</title>
<style>
:root { ${theme} }
* { box-sizing: border-box; }
body { margin: 0; padding: 40px 24px 64px; background: var(--bg); color: var(--text); font-family: var(--font); }
main { max-width: 46rem; margin: 0 auto; }
.page-title { margin: 0 0 4px; font-size: 26px; line-height: 1.35; letter-spacing: -0.01em; word-break: keep-all; overflow-wrap: anywhere; }
.page-note { margin: 0 0 28px; color: var(--text-2); font-size: 13px; }
:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 3px; }
.markdown { font-size: 16px; }
${markdownStyles}
@media print { body { padding: 0; background: #fff; color: #000; } a { color: #000; } }
</style>
</head>
<body>
<main>
<h1 class="page-title">${escapeHTML(title)}</h1>
<p class="page-note">Agent Office에서 연 사본입니다. 여기서는 내용을 고칠 수 없습니다.</p>
${note}${body}
</main>
</body>
</html>
`;
}

type Mode = 'read' | 'raw';
const modes: { id: Mode; label: string }[] = [{id: 'read', label: '읽기'}, {id: 'raw', label: '원문'}];

// ReadableText shows a Markdown file formatted, with its source one tab away
// and a way to read it in a window of its own.
export function ReadableText({content, title, truncated}: { content: string; title: string; truncated?: boolean }) {
    const tooLong = content.length > maxRenderedLength;
    const [mode, setMode] = useState<Mode>(tooLong ? 'raw' : 'read');
    const action = useAction();
    const toast = useToast();
    const openWindow = () => action.run(async () => {
        await api.openDocumentWindow(standalonePage({title, content, truncated, theme: currentTheme()}));
        toast('기본 브라우저의 새 창에서 열었습니다');
    });
    return (
        <div className="stack tight">
            <div className="row between nowrap">
                <div style={{flex: 1, minWidth: 0}}><Tabs label="문서 보기 방식" items={modes} value={mode} onChange={setMode}/></div>
                <Button size="sm" variant="ghost" icon={ExternalLink} busy={action.busy} title="기본 브라우저에서 엽니다" onClick={openWindow}>새 창에서 보기</Button>
            </div>
            <ErrorBox error={action.error}/>
            {tooLong ? <p className="muted xsmall">문서가 매우 길어 원문으로 먼저 보여 줍니다. 읽기로 바꾸면 잠시 멈출 수 있습니다.</p> : null}
            {mode === 'read'
                ? <div role="tabpanel" aria-label="읽기" className="doc-scroll" tabIndex={0}><Markdown content={content}/></div>
                : <div role="tabpanel" aria-label="원문"><pre className="content">{content}</pre></div>}
        </div>
    );
}

// MarkdownBlock shows a short piece of Markdown in a card (an answer, a
// report), keeping a long one to a few lines until it is asked for.
export function MarkdownBlock({text}: { text: string }) {
    const [open, setOpen] = useState(false);
    const long = text.length > 1500 || text.split('\n').length > 30;
    return (
        <div className="stack tight">
            <div className={long && !open ? 'md-fold' : undefined}><Markdown content={text}/></div>
            {long ? <div><button type="button" className="link-btn" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? '접기' : '전체 보기'}</button></div> : null}
        </div>
    );
}

// plainText strips Markdown marks, for a one-line preview.
export function plainText(md: string) {
    return md
        .replace(/```[\s\S]*?```/g, ' ')
        .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
        .replace(/^\s*\|?[\s:|-]+\|?\s*$/gm, '')
        .replace(/^\s{0,3}(#{1,6}\s+|>\s?|[-*+]\s+|\d+\.\s+)/gm, '')
        .replace(/\*\*|__|~~|`/g, '')
        .replace(/<br\s*\/?>/gi, ' ')
        .replace(/\|/g, ' ')
        .replace(/\s+/g, ' ')
        .trim();
}

export const isMarkdownFile = (name: string) => /\.(md|markdown)$/i.test(name);
