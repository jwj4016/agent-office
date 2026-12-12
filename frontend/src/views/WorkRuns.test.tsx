import {act, fireEvent, render, screen, waitFor, within} from '@testing-library/react';
import type {ReactNode} from 'react';
import {beforeEach, describe, expect, it, vi} from 'vitest';
import {fakeApi} from '../test/fakeApi';

vi.mock('../api', () => ({api: fakeApi, errorText: (e: unknown) => String(e)}));

import {LiveProvider} from '../live';
import type {AIJob, Assignment, PlanJobView, Project, RunDetail, StoredEvent, WorkItem, WorkPlanStep, WorkPlanView} from '../types';
import {ToastProvider} from '../ui';
import {AutoStartBanner} from './Automation';
import {nextKind, WorkTabs} from './WorkRuns';

const project: Project = {id: 'prj-1', organizationId: 'org-default', name: '캠페인', goal: '', instructions: '', workspacePath: '',
    budget: {}, mode: 'review', status: 'active', createdAt: '', updatedAt: ''};
const item: WorkItem = {
    id: 'w1', projectId: 'prj-1', kind: 'work', parentId: '', departmentId: 'dev', assigneeAssignmentId: '', title: '구현 검토', description: '',
    doneCriteria: '일정 정리', priority: 'normal', status: 'received', statusReason: '', categories: [], dueAt: '', createdAt: '', updatedAt: 't1', closedAt: '', reviewBeforeStart: false,
};
const assignments = [{id: 'a-dev', displayName: '개발 AI', actorKind: 'ai'}] as Assignment[];

const view = (over: Partial<WorkPlanView> = {}): WorkPlanView => ({
    plan: {workItemId: 'w1', projectId: 'prj-1', assignmentId: 'a-dev', instructions: '', materials: '', outputs: [{key: 'result', type: 'markdown'}], workflowVersionId: '', updatedAt: ''},
    saved: false, preview: '', problem: '', approval: {by: '', at: '', valid: false}, ...over,
});
const run = (over: Partial<RunDetail>): RunDetail => ({
    id: 'run-1', projectId: 'prj-1', versionId: 'v1', versionNumber: 1, title: '업무: 구현 검토', status: 'succeeded', paused: false,
    steps: [{id: 'work', title: '구현 검토', kind: 'task', status: 'succeeded', assignmentId: 'a-dev', attemptId: 'att', generation: 1, attempt: 1, round: 0,
        artifacts: [{id: 'art-1', outputKey: 'result', version: 1, type: 'markdown', path: '', hash: '', validity: 'valid'}]}],
    ...over,
} as RunDetail);

const onChanged = vi.fn();
const onOpenRun = vi.fn();
const Shell = ({children}: { children: ReactNode }) => <LiveProvider><ToastProvider>{children}</ToastProvider></LiveProvider>;
const renderIt = (over: Partial<WorkItem> = {}) => render(<Shell><WorkTabs project={project} item={{...item, ...over}} assignments={assignments} onChanged={onChanged} onOpenRun={onOpenRun}
                                                                              onOpenRules={onOpenRules}/></Shell>);
const onOpenRules = vi.fn();
const tab = async (name: string) => fireEvent.click(await screen.findByRole('tab', {name}));

beforeEach(() => {
    vi.clearAllMocks();
    fakeApi.workRuns.mockResolvedValue([]);
    fakeApi.planJobs.mockResolvedValue([]);
});

const job = (over: Partial<AIJob>): AIJob => ({
    id: 'aij-1', projectId: 'prj-1', kind: 'plan', lane: 'interactive', requestKey: 'k', workItemId: 'w1', assignmentId: 'a-dev',
    status: 'ready', error: '', holdReason: '', maxAttempts: 3, attempts: 1, appliedAt: '', createdAt: '', updatedAt: '', ...over,
});
const proposal = {assignmentId: 'a-dev', instructions: '화면별로 나눈다', materials: '', outputs: [{key: 'review', type: 'markdown' as const}], notes: '3개 가정'};

describe('work plan and runs', () => {
    it('saves a plan before anything can run', async () => {
        fakeApi.workPlan.mockResolvedValue(view());
        fakeApi.saveWorkPlan.mockResolvedValue(view().plan);
        renderIt();
        fireEvent.click(await screen.findByRole('button', {name: '계획 세우기'}));
        const form = await screen.findByRole('form', {name: '작업 계획'});
        expect(screen.queryByRole('button', {name: '계획대로 실행'})).toBeNull();
        fireEvent.change(within(form).getByLabelText(/작업 지침/), {target: {value: '기존 화면을 먼저 본다'}});
        fireEvent.click(within(form).getByRole('button', {name: '결과물 추가'}));
        fireEvent.change(within(form).getByLabelText('결과물 2 이름'), {target: {value: 'schedule'}});
        fireEvent.change(within(form).getByLabelText('결과물 2 형식'), {target: {value: 'json'}});
        fireEvent.click(within(form).getByRole('button', {name: '계획 저장'}));
        await waitFor(() => expect(fakeApi.saveWorkPlan).toHaveBeenCalledWith(expect.objectContaining({
            projectId: 'prj-1', workItemId: 'w1', assignmentId: 'a-dev', instructions: '기존 화면을 먼저 본다',
            outputs: [{key: 'result', type: 'markdown'}, {key: 'schedule', type: 'json'}],
        })));
    });

    // Events of the service reload the plan; what the person is typing stays.
    it('keeps an unsaved plan when the service records events', async () => {
        fakeApi.workPlan.mockImplementation(async () => view()); // a fresh object per load, like the app
        renderIt();
        await tab('계획');
        const form = await screen.findByRole('form', {name: '작업 계획'});
        fireEvent.change(within(form).getByLabelText(/작업 지침/), {target: {value: '기존 화면을 먼저 본다'}});
        const loads = fakeApi.workPlan.mock.calls.length;
        const receive = (fakeApi.onEvents.mock.calls as unknown as Array<[(events: StoredEvent[]) => void]>)[0][0];
        await act(async () => {
            receive([{sequence: 99, id: 'ev', projectId: 'prj-1', runId: '', stepAttemptId: '', kind: 'run.completed', payload: {}, createdAt: ''} as never]);
            await new Promise((r) => setTimeout(r, 150));
        });
        await waitFor(() => expect(fakeApi.workPlan.mock.calls.length).toBeGreaterThan(loads));
        expect(within(screen.getByRole('form', {name: '작업 계획'})).getByLabelText(/작업 지침/)).toHaveValue('기존 화면을 먼저 본다');
    });

    it('runs the saved plan, shows the result and sends a change request', async () => {
        fakeApi.workPlan.mockResolvedValue(view({saved: true, preview: '## 업무\n구현 검토\n\n## 완료 조건\n일정 정리'}));
        fakeApi.workRuns.mockResolvedValue([run({})]);
        fakeApi.readArtifact.mockResolvedValue({id: 'art-1', outputKey: 'result', version: 1, type: 'markdown', path: '', hash: '', validity: 'valid',
            stepId: 'work', content: '# 검토 결과\n2주 소요', binary: false, truncated: false, hashOk: true});
        fakeApi.startWork.mockResolvedValue({runId: 'run-2', issues: []});
        renderIt();
        expect(await screen.findByText('작업이 끝났습니다. 결과를 보고 완료해 주세요')).toBeInTheDocument();
        fireEvent.click(await screen.findByRole('button', {name: 'result 결과'}));
        expect(await screen.findByText(/2주 소요/)).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: 'v1 실행 보기'}));
        expect(onOpenRun).toHaveBeenCalledWith('run-1');
        const form = screen.getByRole('form', {name: '수정 요청'});
        fireEvent.change(within(form).getByLabelText('수정 요청 내용'), {target: {value: '일정 근거 추가'}});
        fireEvent.click(within(form).getByRole('button', {name: '수정 요청하고 다시 실행'}));
        await waitFor(() => expect(fakeApi.startWork).toHaveBeenCalledWith('prj-1', 'w1', '일정 근거 추가'));
        expect(onChanged).toHaveBeenCalled();
        await tab('계획');
        expect(await screen.findByText('실행에 전달되는 내용 보기')).toBeInTheDocument();
    });

    it('does not start a second run while one is active', async () => {
        fakeApi.workPlan.mockResolvedValue(view({saved: true, preview: '...'}));
        fakeApi.workRuns.mockResolvedValue([run({status: 'running'})]);
        renderIt();
        expect(await screen.findByText('AI가 작업 중입니다')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: '계획대로 실행'})).toBeNull();
        await tab('계획');
        expect(screen.getByRole('button', {name: '계획 편집'})).toBeDisabled();
        await tab('결과');
        expect(screen.getByRole('button', {name: '그대로 다시 실행'})).toBeDisabled();
    });

    it('explains why a saved plan cannot run', async () => {
        fakeApi.workPlan.mockResolvedValue(view({saved: true, problem: '닫힌 업무는 실행할 수 없습니다. 먼저 다시 여세요'}));
        renderIt();
        expect(await screen.findByText('닫힌 업무는 실행할 수 없습니다. 먼저 다시 여세요')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: '계획대로 실행'})).toBeNull();
    });
});

describe('AI plan proposals', () => {
    it('asks for a plan with a fresh request id per click and applies a ready proposal', async () => {
        fakeApi.workPlan.mockResolvedValue(view());
        fakeApi.requestWorkPlan.mockResolvedValue(job({status: 'pending'}));
        fakeApi.planJobs.mockResolvedValue([{job: job({}), proposal, stale: false}] satisfies PlanJobView[]);
        fakeApi.applyPlanJob.mockResolvedValue(view().plan);
        renderIt();
        await tab('계획');
        const card = await screen.findByLabelText('AI 계획 제안');
        expect(within(card).getByText('화면별로 나눈다')).toBeInTheDocument();
        expect(within(card).getByText('review (문서)')).toBeInTheDocument();
        fireEvent.click(within(card).getByRole('button', {name: '이 계획 적용'}));
        await waitFor(() => expect(fakeApi.applyPlanJob).toHaveBeenCalledWith('prj-1', 'aij-1'));
        expect(fakeApi.startWork).not.toHaveBeenCalled();
        // While a request is being sent the button is locked; the next
        // click after it is a new request with a new id.
        const ask = screen.getByRole('button', {name: 'AI에게 계획 제안 받기'});
        fireEvent.click(ask);
        fireEvent.click(ask);
        await waitFor(() => expect(fakeApi.requestWorkPlan).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(ask).not.toBeDisabled());
        fireEvent.click(ask);
        await waitFor(() => expect(fakeApi.requestWorkPlan).toHaveBeenCalledTimes(2));
        const [first, second] = fakeApi.requestWorkPlan.mock.calls.map((c) => c[2]);
        expect(first).toBeTruthy();
        expect(first).not.toBe(second);
    });

    it('refuses a stale proposal and offers a retry after a failure', async () => {
        fakeApi.workPlan.mockResolvedValue(view());
        fakeApi.planJobs.mockResolvedValue([{job: job({}), proposal, stale: true}] satisfies PlanJobView[]);
        const {unmount} = renderIt();
        await tab('계획');
        const card = await screen.findByLabelText('AI 계획 제안');
        expect(within(card).getByText('업무가 바뀜')).toBeInTheDocument();
        expect(within(card).getByRole('button', {name: '이 계획 적용'})).toBeDisabled();
        unmount();

        fakeApi.planJobs.mockResolvedValue([{job: job({status: 'failed', error: 'rate limited', attempts: 3}), stale: false}] satisfies PlanJobView[]);
        renderIt();
        await tab('계획');
        expect(await screen.findByText(/rate limited \(시도 3회\)/)).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: '다시 시도'}));
        await waitFor(() => expect(fakeApi.retryAIJob).toHaveBeenCalledWith('prj-1', 'aij-1'));
    });
});

describe('automatic mode on a work item', () => {
    it('runs a confirmed workflow version as it is, without change requests', async () => {
        fakeApi.workflowChoices.mockResolvedValue([{versionId: 'wv-1', workflowId: 'wf-1', title: '정기 배포', number: 2, createdAt: ''}]);
        fakeApi.workPlan.mockResolvedValue(view());
        fakeApi.saveWorkPlan.mockResolvedValue(view().plan);
        renderIt();
        await tab('계획');
        const form = await screen.findByRole('form', {name: '작업 계획'});
        await screen.findByRole('option', {name: '업무 흐름: 정기 배포 2판'});
        fireEvent.change(within(form).getByLabelText(/실행 방식/), {target: {value: 'wv-1'}});
        expect(within(form).queryByLabelText(/작업 지침/)).toBeNull();
        fireEvent.click(within(form).getByRole('button', {name: '계획 저장'}));
        await waitFor(() => expect(fakeApi.saveWorkPlan).toHaveBeenCalledWith(expect.objectContaining({workflowVersionId: 'wv-1'})));
    });

    it('hides the change request for a linked workflow', async () => {
        fakeApi.workPlan.mockResolvedValue(view({saved: true, preview: '업무 흐름', plan: {...view().plan, workflowVersionId: 'wv-1'}}));
        fakeApi.workRuns.mockResolvedValue([run({})]);
        renderIt();
        expect(await screen.findByRole('button', {name: '그대로 다시 실행'})).toBeEnabled();
        expect(screen.queryByRole('form', {name: '수정 요청'})).toBeNull();
        await tab('계획');
        expect(screen.queryByRole('button', {name: 'AI에게 계획 제안 받기'})).toBeNull();
    });

    it('keeps a review before starting and shows a voided approval and the auto start', async () => {
        fakeApi.workPlan.mockResolvedValue(view({saved: true, approval: {by: 'auto', at: '', valid: false},
            autoStart: {id: 'as-1', projectId: 'prj-1', projectName: '캠페인', workItemId: 'w1', workTitle: '구현 검토', departmentId: 'dev', causeSequence: 3,
                status: 'review', planJobId: '', runId: '', reason: '결과 형식 ‘code_change’는 개발팀의 자동 작업 범위 밖입니다', note: '', createdAt: '', updatedAt: ''}}));
        fakeApi.updateWorkItem.mockResolvedValue({...item, reviewBeforeStart: true});
        renderIt();
        expect(await screen.findByText(/자동 작업 범위 밖/)).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: '다시 확인'}));
        await waitFor(() => expect(fakeApi.retryAutoStart).toHaveBeenCalledWith('prj-1', 'as-1'));
        await tab('계획');
        expect(await screen.findByText(/자동 시작 승인 · 이후 계획·조건·자료·담당자가 바뀜/)).toBeInTheDocument();
        fireEvent.click(screen.getByRole('checkbox', {name: '자동 모드에서도 시작 전에 직접 검토'}));
        await waitFor(() => expect(fakeApi.updateWorkItem).toHaveBeenCalledWith(expect.objectContaining({id: 'w1', reviewBeforeStart: true})));
    });

    const review = {id: 'as-1', projectId: 'prj-1', projectName: '캠페인', workItemId: 'w1', workTitle: '구현 검토', departmentId: 'dev', causeSequence: 3,
        status: 'review' as const, planJobId: '', runId: '', reason: '결과 형식 ‘코드 변경’은(는) 개발팀의 자동 작업 범위 밖입니다', note: '', createdAt: '', updatedAt: ''};

    it('starts just this work when asked, and leaves the department rules alone', async () => {
        const plan = {...view().plan, outputs: [{key: 'change', type: 'code_change' as const}]};
        fakeApi.workPlan.mockResolvedValue(view({saved: true, plan, autoStart: review}));
        fakeApi.startWork.mockResolvedValue({runId: 'run-2', issues: []});
        renderIt();
        expect(await screen.findByText('코드를 고치는 일이라 자동으로 시작하지 않았습니다')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: '이번만 시작'}));
        await waitFor(() => expect(fakeApi.startWork).toHaveBeenCalledWith('prj-1', 'w1', ''));
        expect(fakeApi.setDepartmentAutomation).not.toHaveBeenCalled();
        expect(onChanged).toHaveBeenCalled();
        fireEvent.click(screen.getByRole('button', {name: '부서 자동화 규칙 열기'}));
        expect(onOpenRules).toHaveBeenCalled();
    });

    it('asks for a plan before it can start just this work', async () => {
        fakeApi.workPlan.mockResolvedValue(view({autoStart: {...review, reason: '자동 실행에는 서비스 예산(토큰 또는 비용)을 먼저 정해야 합니다'}}));
        renderIt();
        fireEvent.click(await screen.findByRole('button', {name: '계획 세우기'}));
        expect(screen.queryByRole('button', {name: '이번만 시작'})).toBeNull();
        expect(await screen.findByRole('form', {name: '작업 계획'})).toBeInTheDocument();
    });

    it('offers it on the review card of the inbox too and shows why it cannot', async () => {
        fakeApi.startWork.mockResolvedValue({runId: '', issues: [{code: 'x', message: '담당자가 없습니다', severity: 'run'}]});
        const onDone = vi.fn();
        render(<Shell><AutoStartBanner a={review} onDone={onDone}/></Shell>);
        fireEvent.click(screen.getByRole('button', {name: '이번만 시작'}));
        expect(await screen.findByText(/담당자가 없습니다/)).toBeInTheDocument();
        expect(onDone).not.toHaveBeenCalled();
    });

    it('reads what the work needs now from its state', () => {
        const saved = view({saved: true});
        expect(nextKind({...item, status: 'done'}, saved, [run({})])).toBe('closed');
        expect(nextKind(item, saved, [run({status: 'running'})])).toBe('running');
        expect(nextKind(item, saved, [run({status: 'waiting'})])).toBe('run_waiting');
        expect(nextKind(item, saved, [run({status: 'running', paused: true})])).toBe('run_waiting');
        expect(nextKind(item, view({saved: true, autoStart: review}), [])).toBe('stopped');
        expect(nextKind(item, view({autoStart: {...review, status: 'planning'}}), [])).toBe('preparing');
        expect(nextKind({...item, status: 'waiting'}, saved, [run({})])).toBe('result');
        expect(nextKind({...item, status: 'blocked'}, saved, [run({status: 'failed'})])).toBe('trouble');
        expect(nextKind(item, saved, [])).toBe('ready');
        expect(nextKind(item, view(), [])).toBe('no_plan');
        expect(nextKind({...item, status: 'in_progress'}, view(), [])).toBe('manual');
    });
});

describe('a plan split into sessions', () => {
    const steps: WorkPlanStep[] = [
        {title: '조사', instructions: '현황을 조사한다', outputs: [{key: 'survey', type: 'markdown'}], uses: null},
        {title: '보고', instructions: '보고서를 쓴다', outputs: [{key: 'report', type: 'report'}], uses: ['survey']},
    ];
    const split = () => view({saved: true, plan: {...view().plan, instructions: '공통 지침', outputs: steps.flatMap((s) => s.outputs), steps}});

    it('shows each session and can fold them into one', async () => {
        fakeApi.workPlan.mockResolvedValue(split());
        fakeApi.saveWorkPlan.mockResolvedValue(split().plan);
        renderIt();
        await tab('계획');
        const list = await screen.findByRole('list', {name: '계획 단계'});
        expect(within(list).getByText('조사')).toBeInTheDocument();
        expect(within(list).getByText(/결과물 report/)).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: '계획 편집'}));
        const form = await screen.findByRole('form', {name: '작업 계획'});
        expect(within(form).queryByLabelText('결과물 1 이름')).toBeNull();
        fireEvent.click(within(form).getByRole('button', {name: '한 세션으로 합치기'}));
        fireEvent.click(within(form).getByRole('button', {name: '계획 저장'}));
        await waitFor(() => expect(fakeApi.saveWorkPlan).toHaveBeenCalledWith(expect.objectContaining({
            steps: [], instructions: '공통 지침\n\n조사\n현황을 조사한다\n\n보고\n보고서를 쓴다',
        })));
    });
});
