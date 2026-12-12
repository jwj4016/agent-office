import {fireEvent, render, screen, waitFor, within} from '@testing-library/react';
import type {ReactNode} from 'react';
import {beforeEach, describe, expect, it, vi} from 'vitest';
import {fakeApi} from '../test/fakeApi';

vi.mock('../api', () => ({api: fakeApi, errorText: (e: unknown) => String(e)}));

import {ToastProvider} from '../ui';
import {isMarkdownFile, Markdown, MarkdownBlock, plainText, ReadableText, standalonePage} from './MarkdownView';

const Shell = ({children}: { children: ReactNode }) => <ToastProvider>{children}</ToastProvider>;

beforeEach(() => vi.clearAllMocks());

describe('Markdown', () => {
    it('formats headings below the screen title, lists and emphasis', () => {
        render(<Markdown content={'# 제목\n\n## 소제목\n\n- 하나\n- **둘**\n'}/>);
        expect(screen.getByRole('heading', {level: 2, name: '제목'})).toHaveClass('md-h1');
        expect(screen.getByRole('heading', {level: 3, name: '소제목'})).toHaveClass('md-h2');
        expect(screen.getAllByRole('listitem')).toHaveLength(2);
        expect(screen.getByText('둘').tagName).toBe('STRONG');
    });

    it('keeps a wide table in its own keyboard-scrollable area', () => {
        render(<Markdown content={'| 항목 | 값 |\n| --- | --- |\n| 전세가율 | 80%<br>추정 |\n'}/>);
        const region = screen.getByRole('region', {name: '표'});
        expect(region).toHaveAttribute('tabindex', '0');
        expect(within(region).getByRole('columnheader', {name: '항목'})).toBeInTheDocument();
        expect(within(region).getByRole('cell', {name: /80%/}).querySelector('br')).not.toBeNull();
    });

    it('opens web links outside the app and leaves other links as text', () => {
        render(<Markdown content={'[누리집](https://example.com/a) [로컬](./b.md)'}/>);
        fireEvent.click(screen.getByRole('link', {name: '누리집'}));
        expect(fakeApi.openExternal).toHaveBeenCalledWith('https://example.com/a');
        expect(screen.queryByRole('link', {name: '로컬'})).toBeNull();
        expect(screen.getByText('로컬')).toBeInTheDocument();
    });

    it('never runs HTML or loads a picture from the document', () => {
        const {container} = render(<Markdown content={'<script>alert(1)</script>\n\n<img src="https://x.test/p.png" onerror="alert(1)">\n\n![지도](https://x.test/m.png)\n\n[위험](javascript:alert(1))'}/>);
        expect(container.querySelector('script')).toBeNull();
        expect(container.querySelector('img')).toBeNull();
        expect(screen.getByText('이미지: 지도')).toBeInTheDocument();
        expect(screen.queryByRole('link', {name: '위험'})).toBeNull();
    });
});

describe('ReadableText', () => {
    it('reads formatted by default and shows the source on request', () => {
        render(<Shell><ReadableText title="보고서" content={'# 제목'}/></Shell>);
        expect(screen.getByRole('heading', {name: '제목'})).toBeInTheDocument();
        fireEvent.click(screen.getByRole('tab', {name: '원문'}));
        expect(screen.queryByRole('heading', {name: '제목'})).toBeNull();
        expect(screen.getByText('# 제목')).toBeInTheDocument();
    });

    it('opens a very long document as plain text', () => {
        render(<Shell><ReadableText title="보고서" content={`# 제목\n${'가'.repeat(300_001)}`}/></Shell>);
        expect(screen.getByRole('tab', {name: '원문'})).toHaveAttribute('aria-selected', 'true');
        expect(screen.queryByRole('heading', {name: '제목'})).toBeNull();
    });
});

describe('a document in its own window', () => {
    it('is opened from the viewer as a formatted page', async () => {
        render(<Shell><ReadableText title="보고서" content={'# 제목\n\n본문'}/></Shell>);
        fireEvent.click(screen.getByRole('button', {name: '새 창에서 보기'}));
        await waitFor(() => expect(fakeApi.openDocumentWindow).toHaveBeenCalledTimes(1));
        const page = fakeApi.openDocumentWindow.mock.calls[0][0];
        expect(page).toContain('<title>보고서</title>');
        expect(page).toContain('본문');
    });

    it('shows why it could not open', async () => {
        fakeApi.openDocumentWindow.mockRejectedValueOnce('브라우저를 열지 못했습니다');
        render(<Shell><ReadableText title="보고서" content="본문"/></Shell>);
        fireEvent.click(screen.getByRole('button', {name: '새 창에서 보기'}));
        expect(await screen.findByText(/브라우저를 열지 못했습니다/)).toBeInTheDocument();
    });

    it('cannot run scripts or reach the network', () => {
        const page = standalonePage({title: '<b>제목</b>', theme: '--text: #000;', content:
            '<script>alert(1)</script>\n\n![지도](https://x.test/m.png)\n\n[누리집](https://example.com)\n\n[위험](javascript:alert(1))'});
        expect(page).toContain("default-src 'none'");
        expect(page).toContain('<title>&lt;b&gt;제목&lt;/b&gt;</title>');
        expect(page).not.toContain('<script');
        expect(page).not.toContain('<img');
        expect(page).not.toContain('javascript:');
        expect(page).toContain('href="https://example.com"');
        expect(page).toContain('rel="noopener noreferrer"');
    });

    it('says when only the start of a document is shown', () => {
        expect(standalonePage({title: 't', content: 'a', truncated: true, theme: ''})).toContain('앞부분만');
    });
});

it('recognizes Markdown files by name', () => {
    expect(isMarkdownFile('보고서.MD')).toBe(true);
    expect(isMarkdownFile('a.markdown')).toBe(true);
    expect(isMarkdownFile('a.json')).toBe(false);
});

describe('Markdown in a card', () => {
    it('shows a short answer whole and formatted', () => {
        const {container} = render(<MarkdownBlock text={'## 결론\n\n**가능**합니다'}/>);
        expect(screen.getByText('가능').tagName).toBe('STRONG');
        expect(container.querySelector('.md-fold')).toBeNull();
        expect(screen.queryByRole('button')).toBeNull();
    });

    it('folds a long report until asked', () => {
        const {container} = render(<MarkdownBlock text={'문단\n\n'.repeat(40)}/>);
        expect(container.querySelector('.md-fold')).not.toBeNull();
        fireEvent.click(screen.getByRole('button', {name: '전체 보기'}));
        expect(container.querySelector('.md-fold')).toBeNull();
        expect(screen.getByRole('button', {name: '접기'})).toHaveAttribute('aria-expanded', 'true');
    });

    it('previews without Markdown marks but keeps snake_case', () => {
        expect(plainText('## 결론\n\n- **가능**합니다 [근거](https://a.b) `display_class`\n\n| 항목 | 값 |\n| --- | --- |\n| 가 | 나 |'))
            .toBe('결론 가능합니다 근거 display_class 항목 값 가 나');
    });
});
