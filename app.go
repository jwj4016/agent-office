package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"agent-office/internal/connect"
	"agent-office/internal/design"
	"agent-office/internal/domain"
	"agent-office/internal/engine"
	"agent-office/internal/export"
	"agent-office/internal/providers"
	"agent-office/internal/secrets"
	"agent-office/internal/storage"
	"agent-office/internal/templates"
	"agent-office/internal/work"
	"agent-office/internal/workspace"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// appVersion is set at release build time with
// -ldflags "-X main.appVersion=<version>".
var appVersion = "0.1.0-dev"

// Wails event names.
const (
	EventPing    = "system:ping"
	EventStored  = "events"
	EventDeltas  = "deltas"
	deltaFlushMs = 100
)

var errNotReady = errors.New("저장소가 준비되지 않았습니다")

// App is the only struct bound to the frontend. Its methods are the whole
// UI-facing API: each validates its inputs and checks project scope, and
// none accepts a shell command or an arbitrary file path.
type App struct {
	ctx     context.Context
	emit    func(ctx context.Context, name string, data ...interface{})
	seq     atomic.Int64
	dataDir string
	db      *storage.DB
	eng     *engine.Engine
	design  *design.Service
	secrets secrets.Store
	initErr error
	// started is closed when startup ends. On Windows Wails runs startup
	// alongside the page load, so early binding calls wait on it.
	started chan struct{}

	testProvider *providers.TestProvider
	stopEngine   context.CancelFunc
	engineDone   chan struct{}
	// work handles department deliveries (service operations).
	work     *work.Processor
	workDone chan struct{}
	// ai runs AI work outside runs (work plans) in two lanes.
	ai     *work.AI
	aiDone chan struct{}
	// auto starts work made from events in auto-mode services.
	auto     *work.AutoStarter
	autoDone chan struct{}
	// sched runs departments' regular checks.
	sched     *work.Scheduler
	schedDone chan struct{}
	// intake decides the requests made to the company and its services.
	intake     *work.Intake
	intakeDone chan struct{}

	deltaMu sync.Mutex
	deltas  map[string]*Delta

	// saveDialog asks where to save a file; tests replace it.
	saveDialog func(ctx context.Context, o runtime.SaveDialogOptions) (string, error)
	checker    *work.Checker
	// reveal shows a file in the system's file manager; tests replace it.
	reveal func(path string) error
	// openFile opens a file in its default program; tests replace it.
	openFile func(path string) error
	// documentWindows overrides where opened documents are written (tests).
	documentWindows string
	// folderDialog asks for a folder (tests replace it).
	folderDialog func(ctx context.Context, o runtime.OpenDialogOptions) (string, error)

	// watcher notices new to-dos; notify shows an OS notification. notify
	// is set once the window exists (domReady); tests set their own.
	watcher    *todoWatcher
	notify     func(title, body string) error
	notifyOnce sync.Once
	// ectx lives as long as the engine and the background loops.
	ectx context.Context
}

func NewApp() *App {
	return &App{emit: runtime.EventsEmit, deltas: map[string]*Delta{}, saveDialog: runtime.SaveFileDialog, reveal: revealInFolder, openFile: openWithDefaultApp, folderDialog: runtime.OpenDirectoryDialog,
		started: make(chan struct{}), watcher: newTodoWatcher()}
}

// waitStarted blocks until startup has finished (Apps built without
// NewApp, as in some tests, do not wait).
func (a *App) waitStarted() {
	if a.started != nil {
		<-a.started
	}
}

// dataDir returns AGENT_OFFICE_DATA_DIR when set (tests, side-by-side
// installs), otherwise the per-user config directory.
func dataDir() (string, error) {
	if d := os.Getenv("AGENT_OFFICE_DATA_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "AgentOffice"), nil
}

func (a *App) startup(ctx context.Context) {
	if a.started != nil {
		defer close(a.started)
	}
	a.ctx = ctx
	a.secrets = secrets.Open()
	dir, err := dataDir()
	if err == nil {
		a.dataDir = dir
		a.db, err = storage.Open(ctx, filepath.Join(dir, "agent-office.db"))
	}
	if err != nil {
		a.initErr = err
		log.Printf("storage init failed: %v", err)
		return
	}
	if err := a.db.RecoverAICalls(ctx); err != nil {
		log.Printf("ai call records: %v", err)
	}
	a.testProvider = &providers.TestProvider{Scripts: map[string][]providers.Step{}}
	diagram, limit := findDiagramSkill(), a.maxActive()
	a.eng = engine.New(engine.Config{
		DB: a.db, DataDir: dir, Providers: a.providerFor,
		MaxActive: limit, ProjectMaxActive: limit,
		Git:       workspace.FindGit(),
		Diagram:   diagram,
		Ephemeral: a.addDelta,
	})
	a.ai = work.NewAI(work.AIConfig{
		DB: a.db, Providers: a.providerFor,
		Hold: func(ctx context.Context, projectID string) (string, error) {
			u, err := a.eng.ProjectUsage(ctx, projectID)
			return u.HoldReason, err
		},
		Kinds: map[string]work.Kind{
			storage.JobPlan:           work.PlanKind{DB: a.db},
			storage.JobJudgment:       work.JudgeKind{DB: a.db, ReadDocument: a.readDocumentText},
			storage.JobCollabDecision: work.CollabKind{DB: a.db, ReadDocument: a.readDocumentText},
		},
	})
	a.auto = work.NewAutoStarter(work.AutoConfig{
		DB: a.db,
		Hold: func(ctx context.Context, projectID string) (string, error) {
			u, err := a.eng.ProjectUsage(ctx, projectID)
			return u.HoldReason, err
		},
		Start: func(ctx context.Context, projectID, workItemID string) (string, error) {
			return a.eng.StartWork(ctx, projectID, workItemID, "")
		},
		Share:  a.eng.ShareRunResults,
		WakeAI: a.ai.Wake,
		Rework: func(ctx context.Context, projectID, workItemID, feedback string) (string, error) {
			return a.eng.StartWork(ctx, projectID, workItemID, feedback)
		},
		WakeCheck: func() { a.checker.Wake() },
	})
	a.checker = work.NewChecker(work.CheckerConfig{DB: a.db, Providers: a.providerFor, Results: a.checkedResults, Wake: a.auto.Wake})
	a.work = work.New(a.db, work.Judge(a.db, a.ai.Wake))
	a.sched = work.NewScheduler(a.db, nil)
	a.intake = work.NewIntake(work.IntakeConfig{
		DB: a.db, Engine: a.eng, Providers: a.providerFor,
		Hold: func(ctx context.Context, projectID string) (string, error) {
			u, err := a.eng.ProjectUsage(ctx, projectID)
			return u.HoldReason, err
		},
	})
	a.db.SetRequestHook(func() {
		a.watcher.Wake()
		a.emit(a.ctx, EventRequestsChanged)
	})
	a.db.Subscribe(func(evs []storage.EventRecord) {
		a.watcher.Wake() // a new to-do may be among them
		a.emit(a.ctx, EventStored, evs)
		a.auto.Wake() // runs, plans and new work move auto starts on
		for _, ev := range evs {
			if domain.IsWorkEvent(ev.Kind) {
				a.work.Wake() // only a signal: the callback must not write
				break
			}
		}
	})
	ectx, cancel := context.WithCancel(context.Background())
	a.ectx = ectx
	a.stopEngine, a.engineDone, a.workDone, a.aiDone, a.autoDone = cancel, make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	a.schedDone, a.intakeDone = make(chan struct{}), make(chan struct{})
	a.design = &design.Service{DB: a.db, Engine: a.eng, Providers: a.providerFor, Connections: a.designConnections, Ctx: ectx,
		DataDir: dir, Diagram: diagram}
	if err := a.design.Recover(ctx); err != nil {
		log.Printf("design recovery: %v", err)
	}
	go func() {
		if err := a.eng.Run(ectx); err != nil {
			log.Printf("engine stopped: %v", err)
		}
		close(a.engineDone)
	}()
	go func() {
		if err := a.work.Run(ectx); err != nil {
			log.Printf("work processor stopped: %v", err)
		}
		close(a.workDone)
	}()
	go func() {
		if err := a.ai.Run(ectx); err != nil {
			log.Printf("work ai stopped: %v", err)
		}
		close(a.aiDone)
	}()
	go func() {
		if err := a.checker.Run(ectx); err != nil {
			log.Printf("result checker: %v", err)
		}
	}()
	go func() {
		if err := a.auto.Run(ectx); err != nil {
			log.Printf("work auto stopped: %v", err)
		}
		close(a.autoDone)
	}()
	go func() {
		if err := a.sched.Run(ectx); err != nil {
			log.Printf("work schedule stopped: %v", err)
		}
		close(a.schedDone)
	}()
	go func() {
		if err := a.intake.Run(ectx); err != nil {
			log.Printf("intake stopped: %v", err)
		}
		close(a.intakeDone)
	}()
	go a.flushDeltas(ectx)
	if perfEnabled() {
		perfLog("startup", map[string]any{"version": appVersion})
		if os.Getenv(perfRunsEnv) != "off" { // off: measure the idle app
			go a.startPerfRuns()
		}
	}
}

func (a *App) onSecondInstance(options.SecondInstanceData) {
	if a.ctx != nil {
		runtime.WindowUnminimise(a.ctx)
		runtime.Show(a.ctx)
	}
}

func (a *App) shutdown(ctx context.Context) {
	if a.stopEngine != nil {
		a.stopEngine()
		<-a.engineDone
		<-a.workDone
		<-a.aiDone
		<-a.autoDone
		<-a.schedDone
		<-a.intakeDone
		a.design.Wait()
	}
	if a.db != nil {
		a.db.Close()
	}
}

// apiKey reads a connection's key from the secret store.
func (a *App) apiKey(c domain.ProviderConnection) (string, error) {
	if c.SecretRef == "" {
		return "", errors.New("API 키가 설정되지 않았습니다")
	}
	key, err := a.secrets.Get(c.SecretRef)
	if errors.Is(err, secrets.ErrNotFound) {
		return "", errors.New("API 키를 찾을 수 없습니다. 연결 설정에서 다시 입력하세요")
	}
	return key, err
}

// providerFor is the connection's provider with every call recorded, so a
// person can read what was actually asked.
func (a *App) providerFor(c domain.ProviderConnection) (providers.Provider, error) {
	p, err := a.connectionProvider(c)
	if err != nil {
		return nil, err
	}
	return providers.Recorded(p, a.db, log.Printf, func(until time.Time, reason string) {
		if err := a.db.HoldProvider(a.ctx, c.ID, reason, until); err != nil {
			log.Printf("provider hold: %v", err)
		}
	}), nil
}

func (a *App) connectionProvider(c domain.ProviderConnection) (providers.Provider, error) {
	cfg := connect.ParseConfig(c.Config)
	prices := providers.Prices{InputPerMTok: cfg.InputPerMTok, OutputPerMTok: cfg.OutputPerMTok}
	switch c.Provider {
	case connect.KindTest:
		return a.testProvider, nil
	case connect.KindCodex:
		exe := c.ExecutablePath
		if exe == "" {
			exe, _ = connect.FindExecutable("codex")
		}
		return &providers.Codex{Executable: exe, Version: appVersion}, nil
	case connect.KindClaude:
		node, script := cfg.Node, cfg.Script
		if node == "" {
			node, _ = connect.FindExecutable("node")
		}
		if script == "" {
			script, _ = connect.FindBridge()
		}
		b := &providers.ClaudeBridge{Node: node, Script: script}
		if cfg.AuthMode != connect.AuthLocalLogin {
			key, err := a.apiKey(c)
			if err != nil {
				return nil, err
			}
			b.APIKey = key
		}
		return b, nil
	case connect.KindClaudeAPI, connect.KindOpenAIAPI:
		key, err := a.apiKey(c)
		if err != nil {
			return nil, err
		}
		return &providers.ModelAPI{Kind: c.Provider, APIKey: key, BaseURL: cfg.BaseURL, Prices: prices}, nil
	}
	return nil, fmt.Errorf("지원하지 않는 연결 종류 %q", c.Provider)
}

// Delta is streamed provider text, batched for the UI.
type Delta struct {
	ProjectID     string `json:"projectId"`
	RunID         string `json:"runId"`
	StepAttemptID string `json:"stepAttemptId"`
	Text          string `json:"text"`
}

func (a *App) addDelta(projectID string, ev providers.Event) {
	var p providers.TextPayload
	json.Unmarshal(ev.Payload, &p)
	a.deltaMu.Lock()
	defer a.deltaMu.Unlock()
	d := a.deltas[ev.StepAttemptID]
	if d == nil {
		d = &Delta{ProjectID: projectID, RunID: ev.RunID, StepAttemptID: ev.StepAttemptID}
		a.deltas[ev.StepAttemptID] = d
	}
	d.Text += p.Text
}

// flushDeltas sends streamed text about every 100ms (spec §11).
func (a *App) flushDeltas(ctx context.Context) {
	t := time.NewTicker(deltaFlushMs * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.deltaMu.Lock()
		var batch []Delta
		for _, d := range a.deltas {
			batch = append(batch, *d)
		}
		a.deltas = map[string]*Delta{}
		a.deltaMu.Unlock()
		if len(batch) > 0 {
			a.emit(a.ctx, EventDeltas, batch)
		}
	}
}

// uiErr turns internal errors into messages the person can act on.
func uiErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, storage.ErrNotInProject):
		return errors.New("이 서비스에서 찾을 수 없는 항목입니다")
	case errors.Is(err, storage.ErrConflict):
		return errors.New("다른 곳에서 먼저 수정되었습니다. 새로 불러온 뒤 다시 시도하세요")
	case errors.Is(err, storage.ErrArchived):
		return errors.New("보관된 서비스는 수정할 수 없습니다")
	case errors.Is(err, storage.ErrRoleCycle):
		return errors.New("상위 역할을 이렇게 지정하면 순환이 생깁니다")
	case errors.Is(err, storage.ErrRoleInUse):
		return errors.New("담당자가 있는 역할은 삭제할 수 없습니다")
	case errors.Is(err, storage.ErrInvalid):
		return errors.New(strings.TrimPrefix(err.Error(), storage.ErrInvalid.Error()+": "))
	case errors.Is(err, storage.ErrNotFound):
		return errors.New("찾을 수 없는 항목입니다. 화면을 새로 고치세요")
	case errors.Is(err, design.ErrNotReady):
		return errors.New("이미 적용했거나 아직 준비되지 않은 설계안입니다")
	case errors.Is(err, design.ErrInvalid):
		return errors.New(strings.TrimPrefix(err.Error(), design.ErrInvalid.Error()+": "))
	case errors.Is(err, engine.ErrStale):
		return errors.New("이미 처리되었거나 더 이상 유효하지 않은 요청입니다. 화면을 새로 고치세요")
	}
	return err
}

func (a *App) ready() error {
	a.waitStarted()
	if a.db == nil || a.eng == nil {
		if a.initErr != nil {
			return fmt.Errorf("%w: %v", errNotReady, a.initErr)
		}
		return errNotReady
	}
	return nil
}

// ---- system ----

// PingResult is returned by Ping and also sent as the EventPing payload.
type PingResult struct {
	Sequence int64  `json:"sequence"`
	Message  string `json:"message"`
	At       string `json:"at"`
}

// Ping echoes the message back and emits the same result as an event.
func (a *App) Ping(message string) PingResult {
	res := PingResult{Sequence: a.seq.Add(1), Message: message, At: time.Now().UTC().Format(time.RFC3339Nano)}
	if a.ctx != nil {
		a.emit(a.ctx, EventPing, res)
	}
	return res
}

// SystemStatus describes where data lives and how secrets are kept.
type SystemStatus struct {
	DataDir           string `json:"dataDir"`
	SchemaVersion     int    `json:"schemaVersion"`
	SecretsPersistent bool   `json:"secretsPersistent"`
	Version           string `json:"version"`
	Error             string `json:"error"`
	// Perf is true when the app was started for measurement (perf.go).
	Perf bool `json:"perf"`
}

func (a *App) SystemStatus() SystemStatus {
	a.waitStarted()
	st := SystemStatus{DataDir: a.dataDir, Version: appVersion, Perf: perfEnabled()}
	if a.secrets != nil {
		st.SecretsPersistent = a.secrets.Persistent()
	}
	if a.initErr != nil || a.db == nil {
		if a.initErr != nil {
			st.Error = a.initErr.Error()
		}
		return st
	}
	st.SchemaVersion, _ = a.db.SchemaVersion(a.ctx)
	return st
}

func (a *App) GetSettings() (map[string]string, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.db.Settings(a.ctx)
}

func (a *App) SetSetting(key, value string) error {
	if err := a.ready(); err != nil {
		return err
	}
	if err := a.db.SetSetting(a.ctx, key, value); err != nil {
		return err
	}
	if key == storage.SettingMaxActive {
		a.eng.SetMaxActive(a.maxActive())
	}
	return nil
}

// maxActive is the stored limit on AI steps running at once, or the
// default when none (or an unreadable one) is stored.
func (a *App) maxActive() int {
	settings, err := a.db.Settings(a.ctx)
	if err != nil {
		return storage.MaxActiveDefault
	}
	n, err := storage.ParseMaxActive(settings[storage.SettingMaxActive])
	if err != nil {
		return storage.MaxActiveDefault
	}
	return n
}

// EventsAfter returns stored events for catch-up after a reload.
func (a *App) EventsAfter(projectID string, after int64) ([]storage.EventRecord, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	evs, err := a.db.EventsAfter(a.ctx, projectID, after, 500)
	if evs == nil {
		evs = []storage.EventRecord{}
	}
	return evs, uiErr(err)
}

// ---- services ----

func (a *App) Dashboard(includeArchived bool) ([]engine.ProjectSummary, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.eng.Dashboard(a.ctx, includeArchived)
}

type ProjectInput struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Goal         string        `json:"goal"`
	Instructions string        `json:"instructions"`
	Mode         string        `json:"mode"`
	Budget       engine.Budget `json:"budget"`
	// WorkspacePath is the service's own folder (e.g. its code). Empty
	// means each run works in a scratch folder in the app's data.
	WorkspacePath string `json:"workspacePath"`
}

// checkWorkspace accepts an existing absolute directory (or empty).
func checkWorkspace(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", nil
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("작업 폴더는 절대 경로여야 합니다")
	}
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		return "", errors.New("작업 폴더를 찾을 수 없습니다")
	}
	return filepath.Clean(p), nil
}

func (a *App) CreateProject(in ProjectInput) (domain.Project, error) {
	if err := a.ready(); err != nil {
		return domain.Project{}, err
	}
	p, err := a.db.CreateProject(a.ctx, domain.Project{Name: in.Name, Goal: in.Goal, Instructions: in.Instructions, Mode: domain.ProjectMode(in.Mode)})
	return p, uiErr(err)
}

func (a *App) UpdateProject(in ProjectInput) (domain.Project, error) {
	if err := a.ready(); err != nil {
		return domain.Project{}, err
	}
	cur, err := a.db.Project(a.ctx, in.ID)
	if err != nil {
		return cur, uiErr(err)
	}
	if (in.Budget.MaxTokens != nil && *in.Budget.MaxTokens <= 0) || (in.Budget.MaxCostUSD != nil && *in.Budget.MaxCostUSD <= 0) {
		return cur, errors.New("예산은 0보다 커야 합니다 (제한하지 않으려면 비워 두세요)")
	}
	if in.Budget.Period != "" && in.Budget.Period != engine.PeriodDay {
		return cur, errors.New("예산 기간은 전체 누적 또는 하루만 고를 수 있습니다")
	}
	ws, err := checkWorkspace(in.WorkspacePath)
	if err != nil {
		return cur, err
	}
	cur.Name, cur.Goal, cur.Instructions, cur.Mode = in.Name, in.Goal, in.Instructions, domain.ProjectMode(in.Mode)
	cur.Budget, _ = json.Marshal(in.Budget)
	cur.WorkspacePath = ws
	p, err := a.db.UpdateProject(a.ctx, cur)
	if err == nil {
		a.eng.Wake() // a raised budget may release held work
	}
	return p, uiErr(err)
}

// ProjectUsage reports AI usage, budget and any hold for a project.
func (a *App) ProjectUsage(projectID string) (engine.Usage, error) {
	if err := a.ready(); err != nil {
		return engine.Usage{}, err
	}
	u, err := a.eng.ProjectUsage(a.ctx, projectID)
	return u, uiErr(err)
}

func (a *App) SetProjectArchived(projectID string, archived bool) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.db.SetProjectArchived(a.ctx, projectID, archived))
}

// ---- organization ----

func (a *App) GetOrganization() (domain.Organization, error) {
	if err := a.ready(); err != nil {
		return domain.Organization{}, err
	}
	return a.db.Organization(a.ctx)
}

func (a *App) UpdateOrganization(name, instructions string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.db.UpdateOrganization(a.ctx, name, instructions))
}

func (a *App) ListRoles() ([]domain.Role, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	roles, err := a.db.Roles(a.ctx)
	if roles == nil {
		roles = []domain.Role{}
	}
	return roles, err
}

func (a *App) SaveRole(r domain.Role) (domain.Role, error) {
	if err := a.ready(); err != nil {
		return r, err
	}
	saved, err := a.db.SaveRole(a.ctx, r)
	return saved, uiErr(err)
}

func (a *App) DeleteRole(id string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.db.DeleteRole(a.ctx, id))
}

func (a *App) ListAssignments(projectID string) ([]domain.Assignment, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	list, err := a.db.Assignments(a.ctx, projectID)
	if list == nil {
		list = []domain.Assignment{}
	}
	return list, uiErr(err)
}

func (a *App) SaveAssignment(as domain.Assignment) (domain.Assignment, error) {
	if err := a.ready(); err != nil {
		return as, err
	}
	saved, err := a.db.SaveAssignment(a.ctx, as)
	return saved, uiErr(err)
}

// InstructionPreview shows the merged instructions an assignment gets.
type InstructionPreview struct {
	Layers   []domain.InstructionLayer `json:"layers"`
	Composed string                    `json:"composed"`
}

func (a *App) InstructionPreview(projectID, assignmentID string) (InstructionPreview, error) {
	if err := a.ready(); err != nil {
		return InstructionPreview{}, err
	}
	layers, err := a.db.InstructionLayers(a.ctx, projectID, assignmentID)
	if err != nil {
		return InstructionPreview{}, uiErr(err)
	}
	return InstructionPreview{Layers: layers, Composed: domain.ComposeInstructions(layers)}, nil
}

// ConnectionView adds readiness to a stored connection. The secret
// itself is never returned, only whether one is stored.
type ConnectionView struct {
	domain.ProviderConnection
	Usable bool           `json:"usable"`
	Note   string         `json:"note"`
	HasKey bool           `json:"hasKey"`
	Config connect.Config `json:"settings"`
}

func (a *App) connectionView(c domain.ProviderConnection) ConnectionView {
	v := ConnectionView{ProviderConnection: c, Config: connect.ParseConfig(c.Config)}
	if c.SecretRef != "" {
		_, err := a.secrets.Get(c.SecretRef)
		v.HasKey = err == nil
	}
	switch {
	case c.Provider == connect.KindTest:
		v.Usable, v.Note = true, "테스트용 가짜 응답입니다. 실제 AI 연결이 아닙니다."
	case c.Verified():
		var vc verified
		json.Unmarshal(c.VerifiedCapabilities, &vc)
		v.Usable, v.Note = true, "실제 호출 확인됨 ("+vc.VerifiedAt+")"
	default:
		v.Note = "실제 호출 시험 전이라 실행할 수 없습니다"
	}
	return v
}

func (a *App) ListConnections() ([]ConnectionView, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	list, err := a.db.Connections(a.ctx)
	out := []ConnectionView{}
	for _, c := range list {
		out = append(out, a.connectionView(c))
	}
	return out, err
}

// ConnectionInput is what the settings form edits.
type ConnectionInput struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Provider       string         `json:"provider"`
	ExecutablePath string         `json:"executablePath"`
	Settings       connect.Config `json:"settings"`
}

// SaveConnection creates or updates a connection. Any change clears its
// verification: it must pass a real call again before it can run.
func (a *App) SaveConnection(in ConnectionInput) (ConnectionView, error) {
	if err := a.ready(); err != nil {
		return ConnectionView{}, err
	}
	switch in.Provider {
	case connect.KindCodex, connect.KindClaude, connect.KindClaudeAPI, connect.KindOpenAIAPI:
	default:
		return ConnectionView{}, fmt.Errorf("지원하지 않는 연결 종류 %q", in.Provider)
	}
	if in.Provider == connect.KindClaude && in.Settings.AuthMode == "" {
		in.Settings.AuthMode = connect.AuthAPIKey
	}
	c := domain.ProviderConnection{ID: in.ID, Name: in.Name, Provider: in.Provider, ExecutablePath: in.ExecutablePath}
	if in.ID != "" {
		cur, err := a.db.Connection(a.ctx, in.ID)
		if err != nil {
			return ConnectionView{}, uiErr(err)
		}
		c.SecretRef = cur.SecretRef
	}
	c.Config, _ = json.Marshal(in.Settings)
	saved, err := a.db.SaveConnection(a.ctx, c)
	if err != nil {
		return ConnectionView{}, uiErr(err)
	}
	return a.connectionView(saved), nil
}

// SetConnectionKey stores an API key in the OS secret store (or session
// memory when none exists); the DB keeps only a secret:// reference.
func (a *App) SetConnectionKey(connectionID, key string) (ConnectionView, error) {
	if err := a.ready(); err != nil {
		return ConnectionView{}, err
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return ConnectionView{}, errors.New("API 키가 비어 있습니다")
	}
	c, err := a.db.Connection(a.ctx, connectionID)
	if err != nil {
		return ConnectionView{}, uiErr(err)
	}
	ref := c.SecretRef
	if ref == "" {
		ref = secrets.NewRef()
	}
	if err := a.secrets.Set(ref, key); err != nil {
		return ConnectionView{}, fmt.Errorf("키를 저장하지 못했습니다: %w", err)
	}
	c.SecretRef = ref
	c.VerifiedCapabilities = nil // a new key must be verified again
	saved, err := a.db.SaveConnection(a.ctx, c)
	if err != nil {
		return ConnectionView{}, uiErr(err)
	}
	return a.connectionView(saved), nil
}

// ClearConnectionKey removes the stored key.
func (a *App) ClearConnectionKey(connectionID string) (ConnectionView, error) {
	if err := a.ready(); err != nil {
		return ConnectionView{}, err
	}
	c, err := a.db.Connection(a.ctx, connectionID)
	if err != nil {
		return ConnectionView{}, uiErr(err)
	}
	if c.SecretRef != "" {
		a.secrets.Delete(c.SecretRef)
	}
	c.SecretRef, c.VerifiedCapabilities = "", nil
	saved, err := a.db.SaveConnection(a.ctx, c)
	if err != nil {
		return ConnectionView{}, uiErr(err)
	}
	return a.connectionView(saved), nil
}

// DetectedPaths suggests executables for the settings form.
type DetectedPaths struct {
	Codex  string `json:"codex"`
	Node   string `json:"node"`
	Bridge string `json:"bridge"`
	Claude string `json:"claude"`
}

func (a *App) DetectPaths() DetectedPaths {
	var d DetectedPaths
	d.Codex, _ = connect.FindExecutable("codex")
	d.Node, _ = connect.FindExecutable("node")
	d.Claude, _ = connect.FindExecutable("claude")
	d.Bridge, _ = connect.FindBridge()
	return d
}

func (a *App) checkTarget(c domain.ProviderConnection) connect.Target {
	t := connect.Target{Kind: c.Provider, ExecutablePath: c.ExecutablePath, Config: connect.ParseConfig(c.Config)}
	if c.SecretRef != "" {
		_, err := a.secrets.Get(c.SecretRef)
		t.HasAPIKey = err == nil
	}
	return t
}

// CheckConnection runs the free checks (executable, version, auth). It
// never calls a model.
func (a *App) CheckConnection(connectionID string) (connect.Report, error) {
	if err := a.ready(); err != nil {
		return connect.Report{}, err
	}
	c, err := a.db.Connection(a.ctx, connectionID)
	if err != nil {
		return connect.Report{}, uiErr(err)
	}
	return connect.Check(a.ctx, a.checkTarget(c)), nil
}

type verified struct {
	VerifiedAt string `json:"verifiedAt"`
	Version    string `json:"version,omitempty"`
	AuthMode   string `json:"authMode,omitempty"`
	Model      string `json:"model,omitempty"`
}

// TestConnectionCall runs the free checks and then one tiny real request
// ("pong"). It uses the person's AI quota, so the UI asks first. Only a
// successful call marks the connection usable.
func (a *App) TestConnectionCall(connectionID, model string) (connect.Report, error) {
	if err := a.ready(); err != nil {
		return connect.Report{}, err
	}
	c, err := a.db.Connection(a.ctx, connectionID)
	if err != nil {
		return connect.Report{}, uiErr(err)
	}
	r := connect.Check(a.ctx, a.checkTarget(c))
	if !r.Passed() {
		r.Steps = append(r.Steps, connect.Step{ID: "call", Label: "실제 호출", Status: connect.Skipped, Detail: "앞 단계 실패로 시도하지 않음"})
		return r, nil
	}
	detail, usedModel, callErr := a.pingProvider(c, model)
	if callErr != nil {
		r.Steps = append(r.Steps, connect.Step{ID: "call", Label: "실제 호출", Status: connect.Failed, Detail: callErr.Error()})
		return r, nil
	}
	r.Steps = append(r.Steps, connect.Step{ID: "call", Label: "실제 호출", Status: connect.OK, Detail: detail})
	r.Ready = true
	vc, _ := json.Marshal(verified{VerifiedAt: time.Now().Format("2006-01-02 15:04"), Version: r.Version,
		AuthMode: connect.ParseConfig(c.Config).AuthMode, Model: usedModel})
	c.VerifiedCapabilities = vc
	if _, err := a.db.SaveConnection(a.ctx, c); err != nil {
		return r, uiErr(err)
	}
	return r, nil
}

// pingProvider asks the provider for the single word "pong" in a scratch
// folder, declining any tool request.
func (a *App) pingProvider(c domain.ProviderConnection, model string) (string, string, error) {
	prov, err := a.providerFor(c)
	if err != nil {
		return "", "", err
	}
	dir, err := os.MkdirTemp("", "agent-office-ping-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(dir)
	req := providers.StartRequest{
		ProjectID: "connection-test", RunID: "connection-test", StepAttemptID: "ping-" + c.ID, StepID: "ping",
		Prompt:    "Reply with exactly the word: pong. Do not use any tools.",
		Workspace: dir, Model: model, Policy: providers.Policy{Sandbox: "read-only"},
	}
	if c.Provider == connect.KindClaudeAPI || c.Provider == connect.KindOpenAIAPI {
		req.OutputSpec = []providers.OutputSpec{{Key: "reply", Type: "markdown", Required: true, Path: filepath.Join(dir, "reply.md")}}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
	defer cancel()
	s, err := prov.Start(ctx, req)
	if err != nil {
		return "", "", err
	}
	var final providers.CompletedPayload
	var usedModel string
	for {
		select {
		case <-ctx.Done():
			s.Cancel(context.Background())
			return "", "", errors.New("3분 안에 응답하지 않았습니다")
		case ev, ok := <-s.Events():
			if !ok {
				if final.Status != providers.StatusSucceeded {
					return "", usedModel, fmt.Errorf("실패: %s", firstNonEmpty(final.Error, final.Status))
				}
				reply := final.Text
				if data, err := os.ReadFile(filepath.Join(dir, "reply.md")); err == nil {
					reply = string(data)
				}
				if !strings.Contains(strings.ToLower(reply), "pong") {
					return "", usedModel, fmt.Errorf("예상과 다른 응답: %.80q", reply)
				}
				return "응답 확인 (" + firstNonEmpty(usedModel, "모델 미보고") + ")", usedModel, nil
			}
			switch ev.Kind {
			case providers.KindStarted:
				var p providers.StartedPayload
				json.Unmarshal(ev.Payload, &p)
				usedModel = p.Model
			case providers.KindApprovalRequest, providers.KindQuestion:
				var p providers.RequestPayload
				json.Unmarshal(ev.Payload, &p)
				s.Respond(context.Background(), providers.Response{RequestID: p.RequestID, Decision: providers.DecisionDecline, Answer: "연결 시험 중입니다"})
			case providers.KindCompleted:
				json.Unmarshal(ev.Payload, &final)
			}
		}
	}
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// EnsureTestConnection creates the built-in test connection if missing.
func (a *App) EnsureTestConnection() (domain.ProviderConnection, error) {
	if err := a.ready(); err != nil {
		return domain.ProviderConnection{}, err
	}
	list, err := a.db.Connections(a.ctx)
	if err != nil {
		return domain.ProviderConnection{}, err
	}
	for _, c := range list {
		if c.Provider == "test" {
			return c, nil
		}
	}
	return a.db.SaveConnection(a.ctx, domain.ProviderConnection{Name: "테스트 AI (가짜 응답)", Provider: "test"})
}

// ---- workflows ----

func (a *App) WorkflowTemplates() []templates.Template { return templates.List() }

func (a *App) ListWorkflows(projectID string) ([]domain.Workflow, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	list, err := a.db.Workflows(a.ctx, projectID)
	if list == nil {
		list = []domain.Workflow{}
	}
	return list, uiErr(err)
}

func (a *App) GetWorkflow(projectID, workflowID string) (domain.Workflow, error) {
	if err := a.ready(); err != nil {
		return domain.Workflow{}, err
	}
	w, err := a.db.Workflow(a.ctx, projectID, workflowID)
	return w, uiErr(err)
}

// CreateWorkflow starts a workflow from a built-in template.
func (a *App) CreateWorkflow(projectID, templateID, title string) (domain.Workflow, error) {
	if err := a.ready(); err != nil {
		return domain.Workflow{}, err
	}
	raw, ok := templates.Get(templateID)
	if !ok {
		return domain.Workflow{}, fmt.Errorf("템플릿 %q가 없습니다", templateID)
	}
	var draft map[string]any
	json.Unmarshal(raw, &draft)
	if title != "" {
		draft["title"] = title
	}
	data, _ := json.Marshal(draft)
	w, err := a.db.CreateWorkflow(a.ctx, projectID, data)
	return w, uiErr(err)
}

func (a *App) SaveWorkflowDraft(projectID, workflowID string, baseRevision int, draft string) (domain.Workflow, error) {
	if err := a.ready(); err != nil {
		return domain.Workflow{}, err
	}
	w, err := a.db.SaveWorkflowDraft(a.ctx, projectID, workflowID, baseRevision, json.RawMessage(draft))
	return w, uiErr(err)
}

func (a *App) ValidateWorkflow(projectID, workflowID string) (storage.ValidationResult, error) {
	if err := a.ready(); err != nil {
		return storage.ValidationResult{}, err
	}
	r, err := a.db.ValidateWorkflow(a.ctx, projectID, workflowID)
	if r.Issues == nil {
		r.Issues = []domain.Issue{}
	}
	return r, uiErr(err)
}

// ConfirmResult is a new version, or the issues that block one.
type ConfirmResult struct {
	Version    *domain.WorkflowVersion  `json:"version"`
	Validation storage.ValidationResult `json:"validation"`
}

func (a *App) ConfirmVersion(projectID, workflowID string, revision int) (ConfirmResult, error) {
	if err := a.ready(); err != nil {
		return ConfirmResult{}, err
	}
	v, res, err := a.db.ConfirmVersion(a.ctx, projectID, workflowID, revision)
	if res.Issues == nil {
		res.Issues = []domain.Issue{}
	}
	var nv *storage.ErrNotVersionable
	if errors.As(err, &nv) {
		return ConfirmResult{Validation: res}, nil
	}
	if err != nil {
		return ConfirmResult{}, uiErr(err)
	}
	return ConfirmResult{Version: &v, Validation: res}, nil
}

// ---- runs ----

// StartResult is a new run id, or the issues that block starting (T04).
type StartResult struct {
	RunID  string         `json:"runId"`
	Issues []domain.Issue `json:"issues"`
}

func (a *App) StartRun(projectID, versionID string) (StartResult, error) {
	if err := a.ready(); err != nil {
		return StartResult{}, err
	}
	id, err := a.eng.StartRun(a.ctx, projectID, versionID)
	var nr *engine.NotRunnableError
	if errors.As(err, &nr) {
		return StartResult{Issues: nr.Issues}, nil
	}
	return StartResult{RunID: id, Issues: []domain.Issue{}}, uiErr(err)
}

func (a *App) ListRuns(projectID string) ([]engine.RunDetail, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	r, err := a.eng.Runs(a.ctx, projectID)
	return r, uiErr(err)
}

func (a *App) GetRun(projectID, runID string) (engine.RunDetail, error) {
	if err := a.ready(); err != nil {
		return engine.RunDetail{}, err
	}
	d, err := a.eng.RunDetail(a.ctx, projectID, runID)
	return d, uiErr(err)
}

func (a *App) PauseRun(projectID, runID string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.eng.PauseRun(a.ctx, projectID, runID))
}

func (a *App) ResumeRun(projectID, runID string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.eng.ResumeRun(a.ctx, projectID, runID))
}

func (a *App) CancelRun(projectID, runID string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.eng.CancelRun(a.ctx, projectID, runID))
}

func (a *App) RetryStep(projectID, runID, stepID string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.eng.RetryStep(a.ctx, projectID, runID, stepID))
}

func (a *App) ReadArtifact(projectID, artifactID string) (engine.ArtifactContent, error) {
	if err := a.ready(); err != nil {
		return engine.ArtifactContent{}, err
	}
	c, err := a.eng.ReadArtifact(a.ctx, projectID, artifactID)
	return c, uiErr(err)
}

// RunMessages lists a run's conversation record.
func (a *App) RunMessages(projectID, runID string) ([]engine.MessageView, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	m, err := a.eng.RunMessages(a.ctx, projectID, runID)
	return m, uiErr(err)
}

// PostNote leaves a proposal or decision for a step's next attempt.
func (a *App) PostNote(projectID, runID, stepID, kind, body string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	id, err := a.eng.PostNote(a.ctx, projectID, runID, stepID, kind, body)
	return id, uiErr(err)
}

// ---- my tasks ----

func (a *App) Inbox() ([]engine.InboxItem, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.eng.Inbox(a.ctx)
}

// ActionResult is the outcome of a human action. Problem is set when a
// submission did not meet the completion criteria; the step stays open.
type ActionResult struct {
	Outcome engine.Outcome `json:"outcome"`
	Problem string         `json:"problem"`
}

func actionResult(out engine.Outcome, err error) (ActionResult, error) {
	var verr *engine.VerificationError
	if errors.As(err, &verr) {
		return ActionResult{Problem: verr.Problem}, nil
	}
	return ActionResult{Outcome: out}, uiErr(err)
}

func (a *App) SubmitHumanResult(projectID, attemptID string, generation int, outputs map[string]string) (ActionResult, error) {
	if err := a.ready(); err != nil {
		return ActionResult{}, err
	}
	return actionResult(a.eng.SubmitHumanResult(a.ctx, projectID, attemptID, generation, outputs))
}

// SubmitReview records a review; outputs holds the review step's other
// outputs (the review report itself is written by the app).
func (a *App) SubmitReview(projectID, attemptID string, generation int, decision, comment string, targets []string, outputs map[string]string) (ActionResult, error) {
	if err := a.ready(); err != nil {
		return ActionResult{}, err
	}
	return actionResult(a.eng.SubmitReview(a.ctx, projectID, attemptID, generation, decision, comment, targets, outputs))
}

func (a *App) DecideApproval(projectID, approvalID string, generation int, decision, reason string, targets []string) (ActionResult, error) {
	if err := a.ready(); err != nil {
		return ActionResult{}, err
	}
	return actionResult(a.eng.DecideApproval(a.ctx, projectID, approvalID, generation, decision, reason, targets))
}

// DecideToolApproval answers an AI's tool request. With remember (and
// accept) the service keeps the rules that waive what it was asked about,
// and its other waiting requests those rules now cover are approved too.
func (a *App) DecideToolApproval(projectID, approvalID string, accept, remember bool) (ActionResult, error) {
	if err := a.ready(); err != nil {
		return ActionResult{}, err
	}
	if accept && remember {
		if _, err := a.eng.RememberToolRules(a.ctx, projectID, approvalID); err != nil {
			return ActionResult{}, uiErr(err)
		}
	}
	res, err := actionResult(a.eng.DecideToolApproval(a.ctx, projectID, approvalID, accept))
	if err == nil && accept && remember {
		a.eng.ApproveAllowedToolRequests(a.ctx, projectID)
	}
	return res, err
}

// ListToolRules lists the kinds of command a service lets AI steps run
// without asking.
func (a *App) ListToolRules(projectID string) ([]storage.ToolRule, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	if err := a.db.CheckScope(a.ctx, projectID); err != nil {
		return nil, uiErr(err)
	}
	list, err := a.db.ToolRules(a.ctx, projectID)
	return list, uiErr(err)
}

// DeleteToolRule takes a rule away; that kind of command asks again.
func (a *App) DeleteToolRule(projectID, id string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.db.DeleteToolRule(a.ctx, projectID, id))
}

func (a *App) AnswerQuestion(projectID, messageID, answer string) (ActionResult, error) {
	if err := a.ready(); err != nil {
		return ActionResult{}, err
	}
	return actionResult(a.eng.AnswerQuestion(a.ctx, projectID, messageID, answer))
}

// ---- AI design ----

// designConnections lists connections the designer may propose, without
// secrets; only connections that passed a real call are usable.
func (a *App) designConnections(ctx context.Context) ([]design.ConnectionInfo, error) {
	list, err := a.db.Connections(ctx)
	if err != nil {
		return nil, err
	}
	out := []design.ConnectionInfo{}
	for _, c := range list {
		v := a.connectionView(c)
		coding := c.Provider == connect.KindCodex || c.Provider == connect.KindClaude || c.Provider == connect.KindTest
		out = append(out, design.ConnectionInfo{ID: c.ID, Name: c.Name, Provider: c.Provider, Usable: v.Usable, Coding: coding})
	}
	return out, nil
}

// DesignInput is the goal request form.
type DesignInput struct {
	Goal         string        `json:"goal"`
	ProjectID    string        `json:"projectId"`
	ProjectName  string        `json:"projectName"`
	HumanTasks   []string      `json:"humanTasks"`
	Mode         string        `json:"mode"`
	ConnectionID string        `json:"connectionId"`
	Model        string        `json:"model"`
	Budget       engine.Budget `json:"budget"`
	// AllowedConnectionIDs is the auto scope for a new service.
	AllowedConnectionIDs []string `json:"allowedConnectionIds"`
}

// DesignView is a design record with its checked result.
type DesignView struct {
	storage.DesignRecord
	Request design.StoredInput `json:"request"`
	Result  *design.Result     `json:"result"`
	// AutoIssues explains why auto mode would not start (auto requests).
	AutoIssues []domain.Issue `json:"autoIssues"`
}

func (a *App) designView(ctx context.Context, rec storage.DesignRecord) DesignView {
	v := DesignView{DesignRecord: rec, AutoIssues: []domain.Issue{}}
	json.Unmarshal(rec.Input, &v.Request)
	if rec.Status == design.StatusReady {
		if r, in, err := a.design.Recheck(ctx, rec.ID); err == nil {
			v.Result = &r
			if in.Mode == "auto" {
				policy, hasBudget := in.AutoPolicy, in.Budget.MaxTokens != nil || in.Budget.MaxCostUSD != nil
				if in.ProjectID != "" {
					if p, err := a.db.Project(ctx, in.ProjectID); err == nil {
						policy = design.AutoPolicy{}
						json.Unmarshal(p.AutoPolicy, &policy)
						var b engine.Budget
						json.Unmarshal(p.Budget, &b)
						hasBudget = b.MaxTokens != nil || b.MaxCostUSD != nil
						if p.Mode != domain.ModeAuto {
							v.AutoIssues = append(v.AutoIssues, domain.Issue{Code: "auto_mode_off", Message: "이 서비스는 자동 구성·실행 모드가 아닙니다", Severity: domain.SevRun})
						}
					}
				}
				v.AutoIssues = append(v.AutoIssues, design.AutoCheck(r, policy, hasBudget)...)
			}
		}
	} else if len(rec.CheckResult) > 2 {
		var r design.Result
		if json.Unmarshal(rec.CheckResult, &r) == nil {
			v.Result = &r
		}
	}
	return v
}

// StartDesign asks the designer AI for a proposal. It uses the chosen
// connection's quota; the UI confirms first.
func (a *App) StartDesign(in DesignInput) (DesignView, error) {
	if err := a.ready(); err != nil {
		return DesignView{}, err
	}
	rec, err := a.design.Start(a.ctx, design.StoredInput{
		Request: design.Request{Goal: in.Goal, ProjectID: in.ProjectID, ProjectName: in.ProjectName, HumanTasks: in.HumanTasks, Mode: in.Mode,
			AutoPolicy: design.AutoPolicy{AllowedConnectionIDs: in.AllowedConnectionIDs}},
		Model: in.Model, Budget: in.Budget,
	}, in.ConnectionID)
	if err != nil {
		return DesignView{}, uiErr(err)
	}
	return a.designView(a.ctx, rec), nil
}

func (a *App) ListDesigns() ([]DesignView, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	list, err := a.db.Designs(a.ctx, 50)
	out := []DesignView{}
	for _, d := range list {
		out = append(out, a.designView(a.ctx, d))
	}
	return out, err
}

func (a *App) GetDesign(id string) (DesignView, error) {
	if err := a.ready(); err != nil {
		return DesignView{}, err
	}
	rec, err := a.db.Design(a.ctx, id)
	if err != nil {
		return DesignView{}, uiErr(err)
	}
	return a.designView(a.ctx, rec), nil
}

// ApplyDesign writes a ready proposal; with auto it also versions and
// starts it when the pre-approved scope allows.
func (a *App) ApplyDesign(id string, auto bool) (design.ApplyResult, error) {
	if err := a.ready(); err != nil {
		return design.ApplyResult{}, err
	}
	r, err := a.design.Apply(a.ctx, id, auto)
	if r.Issues == nil {
		r.Issues = []domain.Issue{}
	}
	return r, uiErr(err)
}

// ReparseDesign re-checks a failed design's stored answer without
// calling the model again.
func (a *App) ReparseDesign(id string) (DesignView, error) {
	if err := a.ready(); err != nil {
		return DesignView{}, err
	}
	if err := a.design.Reparse(a.ctx, id); err != nil {
		return a.GetDesign(id)
	}
	return a.GetDesign(id)
}

func (a *App) DiscardDesign(id string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.design.Discard(a.ctx, id))
}

// ChooseFolder asks the person for a folder (the service's work folder).
// It returns "" when the dialog is cancelled.
func (a *App) ChooseFolder(title, start string) (string, error) {
	if title == "" {
		title = "폴더 선택"
	}
	opts := runtime.OpenDialogOptions{Title: title, CanCreateDirectories: true}
	if st, err := os.Stat(start); err == nil && st.IsDir() {
		opts.DefaultDirectory = start
	}
	return a.folderDialog(a.ctx, opts)
}

// StartWorkflowAssist asks an AI to propose an edit of a workflow draft
// or to draw its pipeline diagram. It uses the chosen connection's quota;
// the UI confirms first.
func (a *App) StartWorkflowAssist(in design.AssistInput) (storage.AssistRecord, error) {
	if err := a.ready(); err != nil {
		return storage.AssistRecord{}, err
	}
	rec, err := a.design.StartAssist(a.ctx, in)
	return rec, uiErr(err)
}

func (a *App) ListWorkflowAssists(projectID, workflowID string) ([]storage.AssistRecord, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	if err := a.db.CheckScope(a.ctx, projectID, storage.Ref{Kind: storage.RefWorkflow, ID: workflowID}); err != nil {
		return nil, uiErr(err)
	}
	list, err := a.db.Assists(a.ctx, workflowID, 200)
	return list, uiErr(err)
}

func (a *App) GetWorkflowAssist(id string) (storage.AssistRecord, error) {
	if err := a.ready(); err != nil {
		return storage.AssistRecord{}, err
	}
	rec, err := a.db.Assist(a.ctx, id)
	return rec, uiErr(err)
}

// checkedResults reads a run's valid results for the checking AI.
func (a *App) checkedResults(ctx context.Context, projectID, runID string) ([]work.CheckedResult, error) {
	d, err := a.eng.RunDetail(ctx, projectID, runID)
	if err != nil {
		return nil, err
	}
	var out []work.CheckedResult
	for _, st := range d.Steps {
		for _, art := range st.Artifacts {
			if art.Validity != "valid" {
				continue
			}
			c, err := a.eng.ReadArtifact(ctx, projectID, art.ID)
			if err != nil {
				return nil, err
			}
			if !c.Binary {
				out = append(out, work.CheckedResult{Key: art.OutputKey, Text: c.Content})
			}
		}
	}
	return out, nil
}

// ProviderHolds lists the AI connections waiting for a usage limit to reset.
func (a *App) ProviderHolds() ([]storage.ProviderHold, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	h, err := a.db.ProviderHolds(a.ctx)
	return h, uiErr(err)
}

// AutopilotLog lists what the app decided in the person's place for a request.
func (a *App) AutopilotLog(projectID, requestID string) ([]storage.AutopilotDecision, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	l, err := a.db.AutopilotLog(a.ctx, projectID, requestID)
	return l, uiErr(err)
}

// AICalls lists what was sent to AIs for a service, newest first; an empty
// projectID lists the company's own calls.
func (a *App) AICalls(projectID string, before int64) (storage.AICallPage, error) {
	if err := a.ready(); err != nil {
		return storage.AICallPage{}, err
	}
	page, err := a.db.AICalls(a.ctx, projectID, before)
	return page, uiErr(err)
}

// AICallDetail reads one call's instructions and prompt.
func (a *App) AICallDetail(projectID, id string) (storage.AICallDetail, error) {
	if err := a.ready(); err != nil {
		return storage.AICallDetail{}, err
	}
	d, err := a.db.AICallDetail(a.ctx, projectID, id)
	return d, uiErr(err)
}

// AIActivity reads one scoped source, with sequence pagination for older logs.
func (a *App) AIActivity(projectID, runID, assistID string, before int64) (storage.ActivityPage, error) {
	if err := a.ready(); err != nil {
		return storage.ActivityPage{}, err
	}
	if (runID == "") == (assistID == "") {
		return storage.ActivityPage{}, uiErr(engine.ErrInvalid)
	}
	if runID != "" {
		if err := a.db.CheckScope(a.ctx, projectID, storage.Ref{Kind: storage.RefRun, ID: runID}); err != nil {
			return storage.ActivityPage{}, uiErr(err)
		}
	} else {
		rec, err := a.db.Assist(a.ctx, assistID)
		if err != nil {
			return storage.ActivityPage{}, uiErr(err)
		}
		if rec.ProjectID != projectID {
			return storage.ActivityPage{}, uiErr(storage.ErrNotInProject)
		}
	}
	page, err := a.db.Activity(a.ctx, projectID, runID, assistID, before)
	return page, uiErr(err)
}

// ApplyWorkflowAssist saves a proposed edit as the workflow's draft.
func (a *App) ApplyWorkflowAssist(id string) (domain.Workflow, error) {
	if err := a.ready(); err != nil {
		return domain.Workflow{}, err
	}
	w, err := a.design.ApplyAssist(a.ctx, id)
	return w, uiErr(err)
}

func (a *App) DiscardWorkflowAssist(id string) error {
	if err := a.ready(); err != nil {
		return err
	}
	return uiErr(a.design.DiscardAssist(a.ctx, id))
}

// WorkflowDiagram returns a pipeline diagram's HTML for the preview.
func (a *App) WorkflowDiagram(id string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	html, err := a.design.AssistDiagram(a.ctx, id)
	return html, uiErr(err)
}

// SaveWorkflowDiagram writes a pipeline diagram where the person chooses.
// It returns "" when the dialog is cancelled.
func (a *App) SaveWorkflowDiagram(id string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	html, err := a.design.AssistDiagram(a.ctx, id)
	if err != nil {
		return "", uiErr(err)
	}
	path, err := a.saveDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "다이어그램 저장", DefaultFilename: "workflow-pipeline.html",
		Filters: []runtime.FileFilter{{DisplayName: "HTML 파일 (*.html)", Pattern: "*.html"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), ".html") {
		path += ".html"
	}
	return path, os.WriteFile(path, []byte(html), 0o644)
}

// SaveArtifactAs copies an AI result file where the person chooses, so
// other programs can open it. The app's own copy stays as it is. It
// returns "" when the dialog is cancelled.
func (a *App) SaveArtifactAs(projectID, artifactID string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	path, err := a.artifactDialog(projectID, artifactID)
	if err != nil || path == "" {
		return "", err
	}
	return path, a.writeArtifactTo(projectID, artifactID, path)
}

// artifactDialog asks where to save a result file; "" when cancelled.
func (a *App) artifactDialog(projectID, artifactID string) (string, error) {
	c, full, err := a.eng.ArtifactFile(a.ctx, projectID, artifactID)
	if err != nil {
		return "", uiErr(err)
	}
	ext := filepath.Ext(full)
	opts := runtime.SaveDialogOptions{Title: "결과 파일 저장", DefaultFilename: c.OutputKey + ext}
	if ext != "" {
		opts.Filters = []runtime.FileFilter{{DisplayName: strings.TrimPrefix(ext, ".") + " 파일 (*" + ext + ")", Pattern: "*" + ext}}
	}
	path, err := a.saveDialog(a.ctx, opts)
	if err != nil || path == "" {
		return "", err
	}
	if ext != "" && !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	return path, nil
}

// writeArtifactTo copies a result file to path.
func (a *App) writeArtifactTo(projectID, artifactID, path string) error {
	_, full, err := a.eng.ArtifactFile(a.ctx, projectID, artifactID)
	if err != nil {
		return uiErr(err)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return uiErr(err)
	}
	return os.WriteFile(path, data, 0o644)
}

// RevealArtifact shows an AI result file in the system's file manager
// (Finder, Explorer). Opening it there must not change it: the app checks
// the file against its recorded hash.
func (a *App) RevealArtifact(projectID, artifactID string) error {
	if err := a.ready(); err != nil {
		return err
	}
	_, full, err := a.eng.ArtifactFile(a.ctx, projectID, artifactID)
	if err != nil {
		return uiErr(err)
	}
	if _, err := os.Stat(full); err != nil {
		return errors.New("결과 파일이 데이터 폴더에 없습니다")
	}
	return a.reveal(full)
}

// FinalCode shows what delivering a succeeded run's code would hand over.
func (a *App) FinalCode(projectID, runID string) (engine.FinalCode, error) {
	if err := a.ready(); err != nil {
		return engine.FinalCode{}, err
	}
	fc, err := a.eng.FinalCode(a.ctx, projectID, runID)
	return fc, uiErr(err)
}

// DeliverCode hands a run's code over: it moves the service's base code
// and copies it into a folder, or makes a result branch in the person's
// repository. The UI asks for the folder first.
func (a *App) DeliverCode(in engine.DeliverInput) (engine.CodeDelivery, error) {
	if err := a.ready(); err != nil {
		return engine.CodeDelivery{}, err
	}
	d, err := a.eng.DeliverCode(a.ctx, in)
	return d, uiErr(err)
}

// SetAutoPolicy sets which connections auto mode may use in a project.
func (a *App) SetAutoPolicy(projectID string, allowedConnectionIDs []string) error {
	if err := a.ready(); err != nil {
		return err
	}
	if err := a.db.CheckScope(a.ctx, projectID); err != nil {
		return uiErr(err)
	}
	raw, _ := json.Marshal(design.AutoPolicy{AllowedConnectionIDs: allowedConnectionIDs})
	return uiErr(a.db.SetAutoPolicy(a.ctx, projectID, raw))
}

// ExportResult says where a service was exported and what it holds.
type ExportResult struct {
	export.Result
	// Path is empty when the person cancelled the save dialog.
	Path string `json:"path"`
}

// ExportProject asks where to save and writes the service's archive
// without keys or login data (T20).
func (a *App) ExportProject(projectID string) (ExportResult, error) {
	path, err := a.exportDialog(projectID)
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	return a.exportTo(projectID, path)
}

// exportDialog asks where to save a service's archive; "" when cancelled.
func (a *App) exportDialog(projectID string) (string, error) {
	var name string
	if err := a.db.Read().QueryRowContext(a.ctx, `SELECT name FROM projects WHERE id = ?`, projectID).Scan(&name); err != nil {
		return "", errors.New("서비스를 찾을 수 없습니다")
	}
	path, err := a.saveDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "서비스 내보내기 (키 제외)",
		DefaultFilename: exportFileName(name, time.Now()),
		Filters:         []runtime.FileFilter{{DisplayName: "ZIP 압축 파일 (*.zip)", Pattern: "*.zip"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		path += ".zip"
	}
	return path, nil
}

// exportTo writes a service's archive to path.
func (a *App) exportTo(projectID, path string) (ExportResult, error) {
	// Write next to the target first so a failure never leaves half a file.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".agent-office-export-*")
	if err != nil {
		return ExportResult{}, err
	}
	defer os.Remove(tmp.Name())
	res, err := export.Project(a.ctx, export.Options{DB: a.db, DataDir: a.dataDir, Secrets: a.secrets, AppVersion: appVersion}, projectID, tmp)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return ExportResult{}, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Result: res, Path: path}, nil
}

// exportFileName is "<service>-내보내기-20261013.zip" with characters
// that file systems reject replaced.
func exportFileName(name string, now time.Time) string {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if clean == "" {
		clean = "서비스"
	}
	return clean + "-내보내기-" + now.Format("20060102") + ".zip"
}

// findDiagramSkill locates the bundled diagram-design plugin and a Python
// to run its self-check. Either may be missing; the engine then checks
// diagrams for format only.
func findDiagramSkill() engine.DiagramSkill {
	plugin, ok := connect.FindDiagramPlugin()
	if !ok {
		log.Printf("diagram-design plugin not found: diagram results are checked for format only")
		plugin = ""
	}
	return engine.DiagramSkill{Plugin: plugin, Python: connect.FindPython()}
}
