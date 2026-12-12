import {act, fireEvent, render, screen, within} from '@testing-library/react';
import {beforeEach, describe, expect, it, vi} from 'vitest';
import {fakeApi} from '../test/fakeApi';

vi.mock('../api', () => ({api: fakeApi, errorText: (e: unknown) => String(e)}));

import {LiveProvider} from '../live';
import type {ServiceRequest} from '../types';
import {Paged, ToastProvider} from '../ui';
import {RequestComposer, RequestList} from './Requests';

const numbers = (n: number) => Array.from({length: n}, (_, i) => `항목${i + 1}`);
const List = ({items, resetKey, start}: { items: string[]; resetKey?: string; start?: 'first' | 'last' }) => (
    <Paged items={items} pageSize={3} label="목록" resetKey={resetKey} start={start}>{(page) => <ul>{page.map((x) => <li key={x}>{x}</li>)}</ul>}</Paged>
);
const shown = () => screen.getAllByRole('listitem').map((li) => li.textContent);
const next = () => fireEvent.click(screen.getByRole('button', {name: '다음'}));

describe('Paged', () => {
    it('has no controls when everything fits', () => {
        render(<List items={numbers(3)}/>);
        expect(screen.queryByRole('navigation')).toBeNull();
    });

    it('moves a page at a time and says where it is', () => {
        render(<List items={numbers(7)}/>);
        expect(shown()).toEqual(['항목1', '항목2', '항목3']);
        expect(screen.getByRole('button', {name: '이전'})).toBeDisabled();
        next();
        expect(shown()).toEqual(['항목4', '항목5', '항목6']);
        expect(screen.getByText('4–6 / 전체 7건')).toBeInTheDocument();
        next();
        expect(shown()).toEqual(['항목7']);
        expect(screen.getByRole('button', {name: '다음'})).toBeDisabled();
    });

    it('stays on its page when the list reloads, and backs off when it shrinks', () => {
        const {rerender} = render(<List items={numbers(7)}/>);
        next();
        next();
        rerender(<List items={numbers(8)}/>);
        expect(shown()).toEqual(['항목7', '항목8']);
        rerender(<List items={numbers(4)}/>);
        expect(shown()).toEqual(['항목4']);
    });

    it('goes back to the start for a new filter', () => {
        const {rerender} = render(<List items={numbers(7)} resetKey="a"/>);
        next();
        rerender(<List items={numbers(7)} resetKey="b"/>);
        expect(shown()[0]).toBe('항목1');
    });

    it('can open on the newest page and follow it', () => {
        const {rerender} = render(<List items={numbers(4)} start="last"/>);
        expect(shown()).toEqual(['항목4']);
        rerender(<List items={numbers(7)} start="last"/>);
        expect(shown()).toEqual(['항목7']);
    });
});

const request = (over: Partial<ServiceRequest>): ServiceRequest => ({
    id: 'r', projectId: 'prj', projectName: '빌라노트', body: '요청', status: 'done', round: 1, items: [], children: [], createdAt: '2026-11-09T10:00:00Z', ...over,
} as ServiceRequest);

describe('RequestList', () => {
    beforeEach(() => vi.clearAllMocks());
    const shell = () => render(<LiveProvider><ToastProvider><RequestList projectId="prj" empty="없음"/></ToastProvider></LiveProvider>);

    it('opens on what needs the person and keeps that expanded', async () => {
        fakeApi.requests.mockResolvedValue([
            request({id: 'a', body: '끝난 요청', status: 'done', answer: '답변입니다'}),
            request({id: 'b', body: '물어본 요청', status: 'question', question: '어느 서비스인가요?'}),
        ] as never);
        shell();
        expect(await screen.findByText('어느 서비스인가요?')).toBeInTheDocument();
        expect(screen.queryByText('끝난 요청')).toBeNull();
        expect(screen.getByRole('tab', {name: /확인 필요/})).toHaveAttribute('aria-selected', 'true');
    });

    it('folds finished requests to a line and unfolds on request', async () => {
        fakeApi.requests.mockResolvedValue([request({id: 'a', body: '끝난 요청', status: 'done', answer: '답변입니다', reason: '바로 답할 수 있다'})] as never);
        shell();
        const card = await screen.findByRole('article');
        expect(within(card).queryByText(/접수 담당의 판단/)).toBeNull();
        expect(within(card).getByText('답변입니다')).toHaveClass('truncate');
        fireEvent.click(within(card).getByRole('button', {name: /자세히 보기/}));
        expect(within(card).getByText(/접수 담당의 판단/)).toBeInTheDocument();
    });

    it('formats an answer as Markdown and previews it without marks', async () => {
        fakeApi.requests.mockResolvedValue([request({id: 'a', body: '끝난 요청', status: 'done', answer: '## 결론\n\n**가능**합니다'})] as never);
        shell();
        const card = await screen.findByRole('article');
        expect(within(card).getByText('결론 가능합니다')).toHaveClass('truncate');
        fireEvent.click(within(card).getByRole('button', {name: /자세히 보기/}));
        expect(within(card).getByRole('heading', {name: '결론'})).toBeInTheDocument();
        expect(within(card).getByText('가능').tagName).toBe('STRONG');
    });

    it('pages a long list and asks the server for enough of it', async () => {
        fakeApi.requests.mockResolvedValue(Array.from({length: 8}, (_, i) => request({id: `r${i}`, body: `요청 ${i}`})) as never);
        shell();
        await screen.findByText('요청 0');
        expect(fakeApi.requests).toHaveBeenCalledWith({projectId: 'prj', limit: 200});
        expect(screen.getAllByRole('article')).toHaveLength(6);
        await act(async () => next());
        expect(screen.getAllByRole('article')).toHaveLength(2);
    });
});

describe('leaving a request to run alone', () => {
    beforeEach(() => vi.clearAllMocks());
    const composer = () => render(<LiveProvider><ToastProvider><RequestComposer projectId="prj"/></ToastProvider></LiveProvider>);

    it('sends an ordinary request unless asked', async () => {
        fakeApi.submitRequest.mockResolvedValue({} as never);
        composer();
        fireEvent.change(screen.getByRole('textbox'), {target: {value: '해 줘'}});
        await act(async () => fireEvent.click(screen.getByRole('button', {name: '요청 보내기'})));
        expect(fakeApi.submitRequest).toHaveBeenCalledWith('prj', '해 줘', '');
        expect(fakeApi.submitAutopilotRequest).not.toHaveBeenCalled();
    });

    it('sends the budget it was given', async () => {
        fakeApi.submitAutopilotRequest.mockResolvedValue({} as never);
        composer();
        fireEvent.change(screen.getByRole('textbox'), {target: {value: '해 줘'}});
        fireEvent.click(screen.getByRole('checkbox', {name: /끝까지 맡기기/}));
        fireEvent.change(screen.getByLabelText(/비용 상한/), {target: {value: '3'}});
        await act(async () => fireEvent.click(screen.getByRole('button', {name: '끝까지 맡기기'})));
        expect(fakeApi.submitAutopilotRequest).toHaveBeenCalledWith('prj', '해 줘', '', {maxCostUsd: 3});
    });

    it('will not send without a budget', () => {
        composer();
        fireEvent.change(screen.getByRole('textbox'), {target: {value: '해 줘'}});
        fireEvent.click(screen.getByRole('checkbox', {name: /끝까지 맡기기/}));
        fireEvent.change(screen.getByLabelText(/비용 상한/), {target: {value: ''}});
        expect(screen.getByRole('button', {name: '끝까지 맡기기'})).toBeDisabled();
    });

    it('marks the request and shows what was decided in the person\u2019s place', async () => {
        fakeApi.requests.mockResolvedValue([request({id: 'a', status: 'done', autopilot: {on: true, maxCostUsd: 5, maxTokens: 1, maxRework: 2}})] as never);
        fakeApi.autopilotLog.mockResolvedValue([{kind: 'check', detail: '결과를 AI가 검증해 완료했습니다', at: '2026-11-09T10:00:00Z'}] as never);
        render(<LiveProvider><ToastProvider><RequestList projectId="prj" empty="없음"/></ToastProvider></LiveProvider>);
        const card = await screen.findByRole('article');
        expect(within(card).getByText('끝까지 맡김')).toBeInTheDocument();
        fireEvent.click(within(card).getByRole('button', {name: /자세히 보기/}));
        expect(await within(card).findByText('AI가 대신 결정한 일 1건')).toBeInTheDocument();
    });
});

