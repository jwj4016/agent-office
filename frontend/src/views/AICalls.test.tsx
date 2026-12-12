import {fireEvent, render, screen, waitFor, within} from '@testing-library/react';
import {useState, type ReactNode} from 'react';
import {beforeEach, describe, expect, it, vi} from 'vitest';
import {fakeApi} from '../test/fakeApi';

vi.mock('../api', () => ({api: fakeApi, errorText: (e: unknown) => String(e)}));

import {LiveProvider} from '../live';
import type {AICall} from '../types';
import {DetailProvider, ToastProvider} from '../ui';
import {AICalls} from './AICalls';

function Shell({children}: {children: ReactNode}) {
    const [detail, setDetail] = useState<ReactNode>(null);
    return <LiveProvider><ToastProvider><DetailProvider value={setDetail}>{children}<aside>{detail}</aside></DetailProvider></ToastProvider></LiveProvider>;
}

const call = (over: Partial<AICall>): AICall => ({
    sequence: 1, id: 'c1', projectId: 'prj', kind: 'judgment', title: '기획팀 판단 AI', runId: '', stepAttemptId: '', jobId: 'j', provider: 'claude',
    model: 'claude-opus-5-5', status: 'succeeded', error: '', promptChars: 1000, instructionChars: 234, inputTokens: 50000, outputTokens: 700,
    costUsd: 0.25, startedAt: '2026-11-03T13:28:51Z', endedAt: '', ...over,
});

describe('AICalls', () => {
    beforeEach(() => {
        fakeApi.aiCalls.mockReset();
        fakeApi.aiCallDetail.mockReset();
    });

    it('explains itself before anything was recorded', async () => {
        fakeApi.aiCalls.mockResolvedValue({calls: [], hasMore: false});
        render(<Shell><AICalls projectId="prj"/></Shell>);
        expect(await screen.findByText('아직 기록된 AI 요청이 없습니다')).toBeTruthy();
    });

    it('shows what was sent when a call is opened', async () => {
        fakeApi.aiCalls.mockResolvedValue({calls: [call({})], hasMore: false});
        fakeApi.aiCallDetail.mockResolvedValue({...call({}), prompt: '# 부서 판단: 기획팀', instructions: '너는 기획 담당', context: {workspace: '/work'}});
        render(<Shell><AICalls projectId="prj"/></Shell>);
        const row = await screen.findByRole('button', {name: /기획팀 판단 AI/});
        expect(row.textContent).toContain('프롬프트 1,234자');
        expect(row.textContent).toContain('입력 50,000 / 출력 700 토큰');
        fireEvent.click(row);
        // Formatted to read, with the exact text one tab away.
        expect(await screen.findByRole('heading', {name: '부서 판단: 기획팀'})).toBeTruthy();
        expect(screen.getByText('너는 기획 담당')).toBeTruthy();
        fireEvent.click(within(screen.getByRole('region', {name: '프롬프트'})).getByRole('tab', {name: '원문'}));
        expect(await screen.findByText('# 부서 판단: 기획팀')).toBeTruthy();
        expect(fakeApi.aiCallDetail).toHaveBeenCalledWith('prj', 'c1');
        expect(screen.getByText(/Claude Code의 기본 지시문/)).toBeTruthy();
    });

    it('filters by kind and shows why a call failed, without inventing a cost', async () => {
        fakeApi.aiCalls.mockResolvedValue({calls: [
            call({}),
            call({id: 'c2', sequence: 2, kind: 'plan', title: '작업 계획 AI', status: 'failed', error: "You've hit your session limit", provider: 'codex', costUsd: null}),
        ], hasMore: false});
        fakeApi.aiCallDetail.mockResolvedValue({...call({}), prompt: 'p', instructions: '', context: {}});
        render(<Shell><AICalls projectId="prj"/></Shell>);
        await screen.findByRole('button', {name: /작업 계획 AI/});
        fireEvent.change(screen.getByLabelText('종류'), {target: {value: 'plan'}});
        expect(screen.queryByRole('button', {name: /기획팀 판단 AI/})).toBeNull();
        fireEvent.click(screen.getByRole('button', {name: /작업 계획 AI/}));
        expect(await screen.findByText("You've hit your session limit")).toBeTruthy();
        expect(screen.getByText(/비용 보고 없음/)).toBeTruthy();
    });

    it('loads older calls on request', async () => {
        fakeApi.aiCalls.mockImplementation(async (_p: string, before = 0) => before
            ? {calls: [call({id: 'old', sequence: 1, title: '오래된 요청'})], hasMore: false}
            : {calls: [call({id: 'new', sequence: 5, title: '새 요청'})], hasMore: true});
        render(<Shell><AICalls projectId="prj"/></Shell>);
        fireEvent.click(await screen.findByRole('button', {name: /이전 기록 더 보기/}));
        await waitFor(() => expect(screen.getByRole('button', {name: /오래된 요청/})).toBeTruthy());
        expect(fakeApi.aiCalls).toHaveBeenLastCalledWith('prj', 5);
        expect(screen.queryByRole('button', {name: /이전 기록 더 보기/})).toBeNull();
    });
});
