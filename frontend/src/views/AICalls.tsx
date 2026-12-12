import {ChevronDown, Copy, FileSearch, MessageSquareText} from 'lucide-react';
import {useEffect, useState} from 'react';
import {api} from '../api';
import {useLoad} from '../live';
import {ReadableText} from './MarkdownView';
import type {AICall, AICallDetail} from '../types';
import {Banner, Button, DetailHeader, EmptyState, ErrorBox, Field, Icon, Loading, shortTime, StatusBadge, type Tone, useAction, useDetail, useToast, Paged} from '../ui';

const kindLabels: Record<string, string> = {
    run: '업무 실행', judgment: '부서 판단', plan: '작업 계획', collab_decision: '협업 결정', consult: '동료 질문', meeting: '회의',
    intake: '요청 접수', report: '요청 보고', staffing: '접수 담당 배치', organize: '조직 정비', design: '설계', assist: '흐름 수정', other: '기타',
};

const statusView: Record<string, {label: string; tone: Tone}> = {
    working: {label: '진행 중', tone: 'info'}, succeeded: {label: '완료', tone: 'ok'}, failed: {label: '실패', tone: 'bad'},
    cancelled: {label: '취소', tone: ''}, interrupted: {label: '중단', tone: 'warn'},
};

const kindLabel = (k: string) => kindLabels[k] ?? k;
const count = (n: number) => n.toLocaleString('ko-KR');
const costText = (c: AICall) => c.costUsd == null ? '비용 보고 없음' : `$${c.costUsd.toFixed(2)}`;

function CallStatus({status}: {status: string}) {
    const v = statusView[status] ?? {label: status, tone: '' as Tone};
    return <StatusBadge tone={v.tone}>{v.label}</StatusBadge>;
}

// AICalls lists what the app actually asked AIs, so a person can check the
// question and what it cost. An empty projectId shows the company's calls.
export function AICalls({projectId}: {projectId: string}) {
    const first = useLoad(() => api.aiCalls(projectId), [projectId], projectId || '*');
    const [older, setOlder] = useState<AICall[]>([]);
    const [more, setMore] = useState<boolean | undefined>(undefined);
    const [kind, setKind] = useState('');
    const [openId, setOpenId] = useState('');
    const action = useAction();
    const setDetail = useDetail();
    useEffect(() => { setOlder([]); setMore(undefined); setKind(''); setOpenId(''); }, [projectId]);
    if (first.error) return <ErrorBox error={first.error}/>;
    if (!first.data) return <Loading/>;
    const newest = first.data.calls;
    const seen = new Set(newest.map((c) => c.id));
    const calls = [...newest, ...older.filter((c) => !seen.has(c.id))];
    const hasMore = more ?? first.data.hasMore;
    if (calls.length === 0) {
        return <EmptyState icon={MessageSquareText} title="아직 기록된 AI 요청이 없습니다" compact>AI를 부르면 보낸 지시문과 프롬프트가 여기에 남습니다.</EmptyState>;
    }
    const kinds = [...new Set(calls.map((c) => c.kind))];
    const shown = kind ? calls.filter((c) => c.kind === kind) : calls;
    const loadOlder = () => action.run(async () => {
        const page = await api.aiCalls(projectId, calls[calls.length - 1].sequence);
        setOlder((cur) => [...cur, ...page.calls]);
        setMore(page.hasMore);
    });
    const open = (c: AICall) => {
        setOpenId(c.id);
        setDetail(<CallDetail projectId={projectId} call={c} onClose={() => { setOpenId(''); setDetail(null); }}/>);
    };
    return (
        <div className="stack">
            <Field label="종류">
                <select value={kind} onChange={(e) => setKind(e.target.value)}>
                    <option value="">전체</option>
                    {kinds.map((k) => <option key={k} value={k}>{kindLabel(k)}</option>)}
                </select>
            </Field>
            <Paged items={shown} pageSize={15} label="AI 요청" resetKey={kind}>{(page) => (
            <ul className="attention" aria-label="AI 요청 목록" style={{listStyle: 'none', padding: 0, margin: 0}}>
                {page.map((c) => (
                    <li key={c.id}>
                        <button type="button" className="row-button" aria-current={openId === c.id} onClick={() => open(c)}>
                            <span className="body">
                                <span className="title">{c.title || kindLabel(c.kind)}</span>
                                <span className="meta">
                                    {shortTime(c.startedAt)} · {kindLabel(c.kind)} · {[c.provider, c.model].filter(Boolean).join(' ')}
                                    {' · '}프롬프트 {count(c.promptChars + c.instructionChars)}자
                                    {c.inputTokens || c.outputTokens ? ` · 입력 ${count(c.inputTokens)} / 출력 ${count(c.outputTokens)} 토큰` : ''}
                                </span>
                            </span>
                            <CallStatus status={c.status}/>
                        </button>
                    </li>
                ))}
            </ul>
            )}</Paged>
            <ErrorBox error={action.error}/>
            {hasMore ? <Button size="sm" variant="ghost" icon={ChevronDown} busy={action.busy} onClick={loadOlder}>이전 기록 더 보기</Button> : null}
        </div>
    );
}

function providerNote(provider: string) {
    if (provider === 'claude') return 'Claude Code의 기본 지시문과 도구 설명이 이 내용 앞에 더 붙습니다. 그 부분은 앱에서 볼 수 없습니다.';
    if (provider === 'codex') return 'Codex의 기본 지시문과 도구 설명이 이 내용 앞에 더 붙습니다. 그 부분은 앱에서 볼 수 없습니다.';
    return '';
}

function CallDetail({projectId, call, onClose}: {projectId: string; call: AICall; onClose: () => void}) {
    const {data, error} = useLoad(() => api.aiCallDetail(projectId, call.id), [projectId, call.id]);
    const note = providerNote(call.provider);
    return (
        <div className="stack">
            <DetailHeader title={call.title || kindLabel(call.kind)} onClose={onClose}/>
            <p className="muted small">
                {shortTime(call.startedAt)} · {kindLabel(call.kind)} · {[call.provider, call.model].filter(Boolean).join(' ')} · <CallStatus status={call.status}/>
            </p>
            {call.error ? <Banner tone="bad">{call.error}</Banner> : null}
            <p className="small" role="note">
                입력 {count(call.inputTokens)} · 출력 {count(call.outputTokens)} 토큰 · {costText(call)}<br/>
                입력 토큰은 이 세션에서 모델이 처리한 누적값입니다. 도구를 쓸 때마다 앞선 대화를 다시 읽으므로 프롬프트 길이보다 훨씬 클 수 있습니다.
            </p>
            {note ? <p className="muted small">{note}</p> : null}
            <ErrorBox error={error}/>
            {data ? <CallText detail={data}/> : error ? null : <Loading/>}
        </div>
    );
}

function CallText({detail}: {detail: AICallDetail}) {
    return (
        <>
            <TextBlock title="프롬프트" text={detail.prompt}/>
            <TextBlock title="지시문" text={detail.instructions} empty="이 요청에는 지시문이 없습니다."/>
            <details>
                <summary><Icon icon={FileSearch} size={14}/> 함께 준 폴더와 결과</summary>
                <pre className="content">{JSON.stringify(detail.context, null, 2)}</pre>
            </details>
        </>
    );
}

function TextBlock({title, text, empty}: {title: string; text: string; empty?: string}) {
    const action = useAction();
    const toast = useToast();
    const copy = () => action.run(async () => {
        await navigator.clipboard.writeText(text);
        toast(`${title}를 복사했습니다`);
    });
    return (
        <section className="stack" aria-label={title}>
            <div className="section-head">
                <h3>{title} <span className="muted small">{count(text.length)}자</span></h3>
                {text ? <Button size="sm" variant="ghost" icon={Copy} onClick={copy}>복사</Button> : null}
            </div>
            <ErrorBox error={action.error}/>
            {text ? <ReadableText content={text} title={title}/> : <p className="muted small">{empty}</p>}
        </section>
    );
}
