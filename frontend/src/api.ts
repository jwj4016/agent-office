// Typed access to the Go bindings. Every call goes through here so tests
// can mock one module.
import * as Go from '../wailsjs/go/main/App';
import {BrowserOpenURL, EventsOn} from '../wailsjs/runtime/runtime';
import type {
    AICall, AICallDetail, Autopilot, AutopilotDecision, ProviderHold, ActionResult, ArtifactContent, Assignment, CheckReport, ConfirmResult, Connection, ConnectionKind, ConnectionSettings, Delta,
    DesignView, ApplyResult, DetectedPaths, ExportResult, Usage, InboxItem, InstructionPreview, MessageView,
    Organization, Project, ProjectSummary, Role, RunDetail, StartResult, StoredEvent, SystemStatus, Template,
    Validation, Workflow, WorkflowSpec, AssistKind, AssistRecord,
    Department, DepartmentTemplate, WorkDetail, WorkFilter, WorkItem, WorkNote, WorkStatus,
    Delivery, DeliveryFilter, DepartmentSchedule, ScheduleView, Subscription, WorkEventView, WorkPlan, WorkPlanView, AIJob, PlanJobView,
    DocumentContent, DocumentFilter, DocumentVersion, ImpactCheck, LinkedDocument, NewDocumentVersion, SharedDocument,
    Decisions, Judgment, Operations, Proposal, ProposalBatch, ProposalEdit, WorkLineage,
    CollabAcceptance, CollabRequest, CollabRequirement, NewCollabRequest, WorkCollab,
    AutoStart, DepartmentAutomation, WorkflowChoice, CodeDeliveryRecord, DeliveryMethod, FinalCode,
    DeskView, IntakeDesk, RequestItem, ServiceRequest, WorkProposalPayload, OrgApplied, OrgView, ToolRule,
} from './types';

// The generated d.ts types differ from the real JSON for raw fields, so
// results are re-typed here.
const call = <T>(p: Promise<unknown>) => p as Promise<T>;

export type ProjectInput = {
    id?: string; name: string; goal: string; instructions: string; mode: string; budget?: { maxTokens?: number; maxCostUsd?: number };
    workspacePath?: string;
};

export const api = {
    systemStatus: () => call<SystemStatus>(Go.SystemStatus()),
    perfMark: (name: string, data: string) => call<void>(Go.PerfMark(name, data)),
    settings: () => call<Record<string, string>>(Go.GetSettings()),
    setSetting: (k: string, v: string) => call<void>(Go.SetSetting(k, v)),

    dashboard: (includeArchived = false) => call<ProjectSummary[]>(Go.Dashboard(includeArchived)),
    createProject: (p: ProjectInput) => call<Project>(Go.CreateProject(p as never)),
    updateProject: (p: ProjectInput) => call<Project>(Go.UpdateProject(p as never)),
    setArchived: (id: string, archived: boolean) => call<void>(Go.SetProjectArchived(id, archived)),
    projectUsage: (id: string) => call<Usage>(Go.ProjectUsage(id)),
    exportProject: (id: string) => call<ExportResult>(Go.ExportProject(id)),

    organization: () => call<Organization>(Go.GetOrganization()),
    updateOrganization: (name: string, instructions: string) => call<void>(Go.UpdateOrganization(name, instructions)),
    roles: () => call<Role[]>(Go.ListRoles()),
    saveRole: (r: Partial<Role>) => call<Role>(Go.SaveRole(r as never)),
    deleteRole: (id: string) => call<void>(Go.DeleteRole(id)),

    departmentTemplates: () => call<DepartmentTemplate[]>(Go.ListDepartmentTemplates()),
    saveDepartmentTemplate: (d: Partial<DepartmentTemplate>) => call<DepartmentTemplate>(Go.SaveDepartmentTemplate(d as never)),
    deleteDepartmentTemplate: (id: string) => call<void>(Go.DeleteDepartmentTemplate(id)),
    departments: (projectId: string) => call<Department[]>(Go.ListDepartments(projectId)),
    saveDepartment: (d: Partial<Department>) => call<Department>(Go.SaveDepartment(d as never)),
    importDepartmentTemplate: (projectId: string, templateId: string) => call<Department>(Go.ImportDepartmentTemplate(projectId, templateId)),
    saveDepartmentAsTemplate: (projectId: string, departmentId: string, name: string) =>
        call<DepartmentTemplate>(Go.SaveDepartmentAsTemplate(projectId, departmentId, name)),
    categories: (projectId: string) => call<string[]>(Go.ProjectCategories(projectId)),
    setCategories: (projectId: string, names: string[]) => call<string[]>(Go.SetProjectCategories(projectId, names)),

    workItems: (projectId: string, filter: WorkFilter = {}) => call<WorkItem[]>(Go.ListWorkItems(projectId, filter as never)),
    workItem: (projectId: string, id: string) => call<WorkDetail>(Go.GetWorkItem(projectId, id)),
    createWorkItem: (w: Partial<WorkItem>) => call<WorkItem>(Go.CreateWorkItem(w as never)),
    updateWorkItem: (w: Partial<WorkItem>) => call<WorkItem>(Go.UpdateWorkItem(w as never)),
    setWorkStatus: (projectId: string, id: string, status: WorkStatus, reason: string) =>
        call<WorkItem>(Go.SetWorkStatus(projectId, id, status, reason)),
    addWorkNote: (projectId: string, id: string, body: string) => call<WorkNote>(Go.AddWorkNote(projectId, id, body)),
    workEvents: (projectId: string, workItemId: string) => call<WorkEventView[]>(Go.ListWorkEvents(projectId, workItemId)),
    subscriptions: (projectId: string, departmentId = '') => call<Subscription[]>(Go.ListSubscriptions(projectId, departmentId)),
    saveSubscription: (s: Partial<Subscription>) => call<Subscription>(Go.SaveSubscription(s as never)),
    schedules: (projectId: string) => call<ScheduleView[]>(Go.ListDepartmentSchedules(projectId)),
    saveSchedule: (s: Partial<DepartmentSchedule>) => call<DepartmentSchedule>(Go.SaveDepartmentSchedule(s as never)),
    deliveries: (projectId: string, filter: DeliveryFilter = {}) => call<Delivery[]>(Go.ListDeliveries(projectId, filter as never)),
    requestDepartmentCheck: (projectId: string, departmentId: string, note: string) =>
        call<void>(Go.RequestDepartmentCheck(projectId, departmentId, note)),
    retryDelivery: (projectId: string, id: string) => call<void>(Go.RetryDelivery(projectId, id)),
    skipDelivery: (projectId: string, id: string, reason: string) => call<void>(Go.SkipDelivery(projectId, id, reason)),
    judgments: (projectId: string, questionStatus = '') => call<Judgment[]>(Go.ListJudgments(projectId, questionStatus)),
    answerJudgment: (projectId: string, id: string, answer: string) => call<void>(Go.AnswerJudgment(projectId, id, answer)),
    closeJudgmentQuestion: (projectId: string, id: string, note: string) => call<void>(Go.CloseJudgmentQuestion(projectId, id, note)),
    proposals: (projectId: string, status = 'proposed') => call<Proposal[]>(Go.ListProposals(projectId, status)),
    acceptProposal: (projectId: string, id: string, edit: ProposalEdit = {}) => call<WorkItem>(Go.AcceptProposal(projectId, id, edit as never)),
    rejectProposal: (projectId: string, id: string, note: string) => call<void>(Go.RejectProposal(projectId, id, note)),
    decideProposals: (projectId: string, ids: string[], accept: boolean, note = '') =>
        call<ProposalBatch>(Go.DecideProposals(projectId, ids, accept, note)),
    pendingDecisions: () => call<Decisions>(Go.PendingDecisions()),
    workLineage: (projectId: string, workItemId: string) => call<WorkLineage>(Go.GetWorkLineage(projectId, workItemId)),
    operations: (projectId: string) => call<Operations>(Go.OperationsOverview(projectId)),
    requestDocumentReview: (projectId: string, departmentId: string, versionIds: string[], note: string) =>
        call<number>(Go.RequestDocumentReview(projectId, departmentId, versionIds, note)),
    workCollab: (projectId: string, workItemId: string) => call<WorkCollab>(Go.GetWorkCollab(projectId, workItemId)),
    collabRequests: (projectId: string, filter: { workItemId?: string; resultWorkItemId?: string; departmentId?: string; open?: boolean } = {}) =>
        call<CollabRequest[]>(Go.ListCollabRequests(projectId, filter as never)),
    requestCollab: (projectId: string, n: NewCollabRequest) => call<CollabRequest>(Go.RequestCollab(projectId, n as never)),
    acceptCollab: (projectId: string, id: string, a: CollabAcceptance = {}) => call<CollabRequest>(Go.AcceptCollab(projectId, id, a as never)),
    askCollab: (projectId: string, id: string, question: string) => call<CollabRequest>(Go.AskCollab(projectId, id, question)),
    answerCollab: (projectId: string, id: string, answer: string) => call<CollabRequest>(Go.AnswerCollab(projectId, id, answer)),
    declineCollab: (projectId: string, id: string, reason: string) => call<CollabRequest>(Go.DeclineCollab(projectId, id, reason)),
    cancelCollab: (projectId: string, id: string, reason: string) => call<CollabRequest>(Go.CancelCollab(projectId, id, reason)),
    setCollabRequirement: (projectId: string, id: string, requirement: CollabRequirement, reason: string) =>
        call<CollabRequest>(Go.SetCollabRequirement(projectId, id, requirement, reason)),
    replaceCollab: (projectId: string, id: string, n: NewCollabRequest, reason: string) =>
        call<CollabRequest>(Go.ReplaceCollab(projectId, id, n as never, reason)),
    reviewCollabDecision: (projectId: string, id: string) => call<CollabRequest>(Go.ReviewCollabDecision(projectId, id)),
    revertCollabDecision: (projectId: string, id: string, reason: string) => call<CollabRequest>(Go.RevertCollabDecision(projectId, id, reason)),
    workflowChoices: (projectId: string) => call<WorkflowChoice[]>(Go.ListWorkflowChoices(projectId)),
    setDepartmentAutomation: (projectId: string, departmentId: string, rules: DepartmentAutomation) =>
        call<Department>(Go.SetDepartmentAutomation(projectId, departmentId, rules as never)),
    autoStarts: (projectId: string, filter: { workItemId?: string; status?: string } = {}) => call<AutoStart[]>(Go.ListAutoStarts(projectId, filter as never)),
    retryAutoStart: (projectId: string, id: string) => call<void>(Go.RetryAutoStart(projectId, id)),
    dismissAutoStart: (projectId: string, id: string, note: string) => call<void>(Go.DismissAutoStart(projectId, id, note)),
    workPlan: (projectId: string, workItemId: string) => call<WorkPlanView>(Go.GetWorkPlan(projectId, workItemId)),
    saveWorkPlan: (p: Partial<WorkPlan>) => call<WorkPlan>(Go.SaveWorkPlan(p as never)),
    startWork: (projectId: string, workItemId: string, feedback: string) => call<StartResult>(Go.StartWork(projectId, workItemId, feedback)),
    workRuns: (projectId: string, workItemId: string) => call<RunDetail[]>(Go.ListWorkRuns(projectId, workItemId)),
    requestWorkPlan: (projectId: string, workItemId: string, requestId: string) =>
        call<AIJob>(Go.RequestWorkPlan(projectId, workItemId, requestId)),
    planJobs: (projectId: string, workItemId: string) => call<PlanJobView[]>(Go.ListPlanJobs(projectId, workItemId)),
    applyPlanJob: (projectId: string, jobId: string) => call<WorkPlan>(Go.ApplyPlanJob(projectId, jobId)),
    retryAIJob: (projectId: string, jobId: string) => call<void>(Go.RetryAIJob(projectId, jobId)),

    documents: (projectId: string, filter: DocumentFilter = {}) => call<SharedDocument[]>(Go.ListDocuments(projectId, filter as never)),
    document: (projectId: string, id: string) => call<SharedDocument>(Go.GetDocument(projectId, id)),
    readDocumentVersion: (projectId: string, versionId: string) => call<DocumentContent>(Go.ReadDocumentVersion(projectId, versionId)),
    shareArtifact: (projectId: string, artifactId: string, doc: NewDocumentVersion) =>
        call<DocumentVersion>(Go.ShareArtifact(projectId, artifactId, doc as never)),
    shareWorkspaceFile: (projectId: string, relPath: string, doc: NewDocumentVersion) =>
        call<DocumentVersion>(Go.ShareWorkspaceFile(projectId, relPath, doc as never)),
    confirmDocumentVersion: (projectId: string, versionId: string, note: string) =>
        call<DocumentVersion>(Go.ConfirmDocumentVersion(projectId, versionId, note)),
    withdrawDocument: (projectId: string, documentId: string, versionId: string, reason: string) =>
        call<void>(Go.WithdrawDocument(projectId, documentId, versionId, reason)),
    linkDocument: (projectId: string, workItemId: string, versionId: string) => call<void>(Go.LinkDocument(projectId, workItemId, versionId)),
    unlinkDocument: (projectId: string, workItemId: string, versionId: string) => call<void>(Go.UnlinkDocument(projectId, workItemId, versionId)),
    workDocuments: (projectId: string, workItemId: string) => call<LinkedDocument[]>(Go.ListWorkDocuments(projectId, workItemId)),
    runDocuments: (projectId: string, runId: string) => call<DocumentVersion[]>(Go.ListRunDocuments(projectId, runId)),
    impactChecks: (projectId: string, workItemId = '', status = '') => call<ImpactCheck[]>(Go.ListImpactChecks(projectId, workItemId, status)),
    closeImpactCheck: (projectId: string, id: string, status: 'resolved' | 'dismissed', note: string) =>
        call<void>(Go.CloseImpactCheck(projectId, id, status, note)),

    assignments: (projectId: string) => call<Assignment[]>(Go.ListAssignments(projectId)),
    saveAssignment: (a: Partial<Assignment>) => call<Assignment>(Go.SaveAssignment(a as never)),
    instructionPreview: (projectId: string, assignmentId: string) =>
        call<InstructionPreview>(Go.InstructionPreview(projectId, assignmentId)),
    connections: () => call<Connection[]>(Go.ListConnections()),
    ensureTestConnection: () => call<Connection>(Go.EnsureTestConnection()),
    saveConnection: (c: { id?: string; name: string; provider: ConnectionKind; executablePath: string; settings: ConnectionSettings }) =>
        call<Connection>(Go.SaveConnection(c as never)),
    setConnectionKey: (id: string, key: string) => call<Connection>(Go.SetConnectionKey(id, key)),
    clearConnectionKey: (id: string) => call<Connection>(Go.ClearConnectionKey(id)),
    checkConnection: (id: string) => call<CheckReport>(Go.CheckConnection(id)),
    testConnectionCall: (id: string, model: string) => call<CheckReport>(Go.TestConnectionCall(id, model)),
    detectPaths: () => call<DetectedPaths>(Go.DetectPaths()),

    templates: () => call<Template[]>(Go.WorkflowTemplates()),
    workflows: (projectId: string) => call<Workflow[]>(Go.ListWorkflows(projectId)),
    workflow: (projectId: string, id: string) => call<Workflow>(Go.GetWorkflow(projectId, id)),
    createWorkflow: (projectId: string, templateId: string, title: string) =>
        call<Workflow>(Go.CreateWorkflow(projectId, templateId, title)),
    saveDraft: (projectId: string, id: string, revision: number, draft: WorkflowSpec) =>
        call<Workflow>(Go.SaveWorkflowDraft(projectId, id, revision, JSON.stringify(draft))),
    validate: (projectId: string, id: string) => call<Validation>(Go.ValidateWorkflow(projectId, id)),
    confirmVersion: (projectId: string, id: string, revision: number) =>
        call<ConfirmResult>(Go.ConfirmVersion(projectId, id, revision)),

    startRun: (projectId: string, versionId: string) => call<StartResult>(Go.StartRun(projectId, versionId)),
    runs: (projectId: string) => call<RunDetail[]>(Go.ListRuns(projectId)),
    run: (projectId: string, runId: string) => call<RunDetail>(Go.GetRun(projectId, runId)),
    pauseRun: (projectId: string, runId: string) => call<void>(Go.PauseRun(projectId, runId)),
    resumeRun: (projectId: string, runId: string) => call<void>(Go.ResumeRun(projectId, runId)),
    cancelRun: (projectId: string, runId: string) => call<void>(Go.CancelRun(projectId, runId)),
    retryStep: (projectId: string, runId: string, stepId: string) => call<void>(Go.RetryStep(projectId, runId, stepId)),
    readArtifact: (projectId: string, artifactId: string) => call<ArtifactContent>(Go.ReadArtifact(projectId, artifactId)),
    // saveArtifactAs returns '' when the person cancelled the save dialog.
    saveArtifactAs: (projectId: string, artifactId: string) => call<string>(Go.SaveArtifactAs(projectId, artifactId)),
    revealArtifact: (projectId: string, artifactId: string) => call<void>(Go.RevealArtifact(projectId, artifactId)),
    finalCode: (projectId: string, runId: string) => call<FinalCode>(Go.FinalCode(projectId, runId)),
    deliverCode: (d: { projectId: string; runId: string; method: DeliveryMethod; folder?: string; useAsWorkspace?: boolean }) =>
        call<CodeDeliveryRecord>(Go.DeliverCode(d as never)),
    deskView: (projectId: string) => call<DeskView>(Go.GetIntakeDesk(projectId)),
    saveDesk: (d: IntakeDesk) => call<IntakeDesk>(Go.SaveIntakeDesk(d as never)),
    removeDesk: (projectId: string) => call<void>(Go.RemoveIntakeDesk(projectId)),
    // An existing service's organization: proposeOrganization waits for the AI.
    latestOrgProposal: (projectId: string) => call<OrgView>(Go.LatestOrgProposal(projectId)),
    proposeOrganization: (projectId: string) => call<OrgView>(Go.ProposeOrganization(projectId)),
    applyOrganization: (projectId: string, proposalId: string, allow: string[]) =>
        call<OrgApplied>(Go.ApplyOrganization(projectId, proposalId, allow)),
    discardOrgProposal: (projectId: string, proposalId: string) => call<void>(Go.DiscardOrgProposal(projectId, proposalId)),
    // staffDesk has an AI set up a new desk ('' for the company); rewriteDesk
    // has it write the desk's instructions again. Both wait for the AI.
    staffDesk: (projectId: string) => call<IntakeDesk>(Go.StaffIntakeDesk(projectId)),
    rewriteDesk: (projectId: string) => call<IntakeDesk>(Go.RewriteIntakeDesk(projectId)),
    createDeskAssignee: (d: { projectId: string; name: string; connectionId: string; model: string; instructions: string }) =>
        call<IntakeDesk>(Go.CreateIntakeAssignee(d as never)),
    // projectId '' is the company.
    submitAutopilotRequest: (projectId: string, body: string, previousId: string, pilot: Partial<Autopilot>) =>
        call<ServiceRequest>(Go.SubmitAutopilotRequest(projectId, body, previousId, {on: true, maxCostUsd: 0, maxTokens: 0, maxRework: 0, ...pilot} as never)),
    autopilotLog: (projectId: string, requestId: string) => call<AutopilotDecision[]>(Go.AutopilotLog(projectId, requestId)),
    providerHolds: () => call<ProviderHold[]>(Go.ProviderHolds()),
    submitRequest: (projectId: string, body: string, previousId = '') => call<ServiceRequest>(Go.SubmitRequest(projectId, body, previousId)),
    requests: (f: { projectId?: string; all?: boolean; statuses?: string[]; limit?: number }) =>
        call<ServiceRequest[]>(Go.ListRequests({projectId: '', all: false, statuses: [], limit: 0, ...f} as never)),
    request: (projectId: string, id: string) => call<ServiceRequest>(Go.GetRequest(projectId, id)),
    answerRequest: (projectId: string, id: string, reply: string) => call<void>(Go.AnswerRequest(projectId, id, reply)),
    closeRequest: (projectId: string, id: string, note: string) => call<void>(Go.CloseRequest(projectId, id, note)),
    cancelRequest: (projectId: string, id: string) => call<void>(Go.CancelRequest(projectId, id)),
    markReportRead: (projectId: string, id: string) => call<void>(Go.MarkReportRead(projectId, id)),
    retryRequest: (projectId: string, id: string) => call<void>(Go.RetryRequest(projectId, id)),
    acceptRequestWork: (projectId: string, itemId: string, edit: WorkProposalPayload) =>
        call<WorkItem>(Go.AcceptRequestWork(projectId, itemId, edit as never)),
    rejectRequestItem: (projectId: string, itemId: string, note: string) => call<void>(Go.RejectRequestItem(projectId, itemId, note)),
    confirmRequestAction: (projectId: string, itemId: string, note: string) => call<void>(Go.ConfirmRequestAction(projectId, itemId, note)),
    // runRequestAction reports cancelled when the person closed a save dialog.
    runRequestAction: (a: { projectId: string; itemId: string; method?: DeliveryMethod; folder?: string; useAsWorkspace?: boolean; note?: string }) =>
        call<{ item: RequestItem; cancelled: boolean }>(Go.RunRequestAction(a as never)),
    runMessages: (projectId: string, runId: string) => call<MessageView[]>(Go.RunMessages(projectId, runId)),
    postNote: (projectId: string, runId: string, stepId: string, kind: 'proposal' | 'decision', body: string) =>
        call<string>(Go.PostNote(projectId, runId, stepId, kind, body)),

    startDesign: (d: {
        goal: string; projectId: string; projectName: string; humanTasks: string[]; mode: string; connectionId: string; model: string;
        budget: { maxTokens?: number; maxCostUsd?: number }; allowedConnectionIds: string[];
    }) => call<DesignView>(Go.StartDesign(d as never)),
    designs: () => call<DesignView[]>(Go.ListDesigns()),
    design: (id: string) => call<DesignView>(Go.GetDesign(id)),
    applyDesign: (id: string, auto: boolean) => call<ApplyResult>(Go.ApplyDesign(id, auto)),
    discardDesign: (id: string) => call<void>(Go.DiscardDesign(id)),
    reparseDesign: (id: string) => call<DesignView>(Go.ReparseDesign(id)),
    setAutoPolicy: (projectId: string, ids: string[]) => call<void>(Go.SetAutoPolicy(projectId, ids)),
    chooseFolder: (title: string, start: string) => call<string>(Go.ChooseFolder(title, start)),

    startAssist: (a: { projectId: string; workflowId: string; kind: AssistKind; request: string; connectionId: string; model: string; parentId?: string; scopeNodeId?: string }) =>
        call<AssistRecord>(Go.StartWorkflowAssist(a as never)),
    assists: (projectId: string, workflowId: string) => call<AssistRecord[]>(Go.ListWorkflowAssists(projectId, workflowId)),
    assist: (id: string) => call<AssistRecord>(Go.GetWorkflowAssist(id)),
    aiCalls: (projectId: string, before = 0) => call<{calls: AICall[]; hasMore: boolean}>(Go.AICalls(projectId, before)),
    aiCallDetail: (projectId: string, id: string) => call<AICallDetail>(Go.AICallDetail(projectId, id)),
    aiActivity: (projectId: string, runId = '', assistId = '', before = 0) =>
        call<{events: StoredEvent[]; hasMore: boolean}>(Go.AIActivity(projectId, runId, assistId, before)),
    applyAssist: (id: string) => call<Workflow>(Go.ApplyWorkflowAssist(id)),
    discardAssist: (id: string) => call<void>(Go.DiscardWorkflowAssist(id)),
    workflowDiagram: (id: string) => call<string>(Go.WorkflowDiagram(id)),
    saveWorkflowDiagram: (id: string) => call<string>(Go.SaveWorkflowDiagram(id)),

    inbox: () => call<InboxItem[]>(Go.Inbox()),
    submitHuman: (projectId: string, attemptId: string, generation: number, outputs: Record<string, string>) =>
        call<ActionResult>(Go.SubmitHumanResult(projectId, attemptId, generation, outputs)),
    submitReview: (projectId: string, attemptId: string, generation: number, decision: string, comment: string,
                   targets: string[], outputs: Record<string, string> = {}) =>
        call<ActionResult>(Go.SubmitReview(projectId, attemptId, generation, decision, comment, targets, outputs)),
    decideApproval: (projectId: string, approvalId: string, generation: number, decision: string, reason: string, targets: string[]) =>
        call<ActionResult>(Go.DecideApproval(projectId, approvalId, generation, decision, reason, targets)),
    // remember keeps "always allow this kind here" for the service.
    decideTool: (projectId: string, approvalId: string, accept: boolean, remember = false) =>
        call<ActionResult>(Go.DecideToolApproval(projectId, approvalId, accept, remember)),
    toolRules: (projectId: string) => call<ToolRule[]>(Go.ListToolRules(projectId)),
    deleteToolRule: (projectId: string, id: string) => call<void>(Go.DeleteToolRule(projectId, id)),
    answer: (projectId: string, messageId: string, answer: string) =>
        call<ActionResult>(Go.AnswerQuestion(projectId, messageId, answer)),
    eventsAfter: (projectId: string, after: number) => call<StoredEvent[]>(Go.EventsAfter(projectId, after)),

    openExternal: (url: string) => BrowserOpenURL(url),
    openDocumentWindow: (page: string) => call<void>(Go.OpenDocumentWindow(page)),
    onEvents: (cb: (evs: StoredEvent[]) => void) => EventsOn('events', cb),
    // onOpenInbox: a to-do notification was clicked (Go: EventOpenInbox).
    onOpenInbox: (cb: () => void) => EventsOn('app.openInbox', cb),
    setWindowFocused: (focused: boolean) => call<void>(Go.SetWindowFocused(focused)),
    onDeltas: (cb: (ds: Delta[]) => void) => EventsOn('deltas', cb),
    // Requests changed (company requests have no service events).
    onRequests: (cb: () => void) => EventsOn('requests:changed', cb),
};

export function errorText(e: unknown): string {
    if (typeof e === 'string') return e;
    if (e instanceof Error) return e.message;
    return String(e);
}
