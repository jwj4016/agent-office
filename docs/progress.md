# 진행 상황

기준 명세: [독립 개발 계획서](agent-office-standalone-implementation-plan.ko.md)

**규칙**
- 항목 1개씩: 구현 → 테스트 → `[x]` 체크 → 아래 로그 갱신
- 카테고리(굵은 소제목) 완료 시 커밋, 마일스톤 게이트 통과 시 사용자 확인 후 다음 단계
- 실제 키·다른 OS가 없어 확인하지 못한 항목은 `⚠️ 미검증`으로 남기고 완료로 표시하지 않음

## 체크리스트


### M0 기술 실증
**환경**
- [x] Go·Node·Wails v2 CLI 설치, `wails doctor` 통과
- [x] `docs/` 진행 파일 4종 생성 (progress·decisions·environment·acceptance)

**프로젝트 골격**
- [x] `wails init` (React+TS+Vite), 디렉터리 구성 (`internal/*`, `runners/claude`, `tests/fixtures`)
- [x] frontend `test`·`typecheck`·`build` 스크립트 (Vitest)
- [x] binding 호출·이벤트 수신 왕복 확인

**저장·비밀정보**
- [x] SQLite(modernc) 연결, migration 번호 관리, 쓰기 직렬화
- [x] 저장 → 앱 재시작 → 복원 확인
- [x] go-keyring 키 저장, 불가 시 세션 메모리 fallback

**AI 최소 실행**
- [x] Provider 공통 인터페이스 (Capabilities·Start·Respond·Cancel·Resume·Events)
- [x] 테스트 provider (fixture 이벤트 재생)
- [x] Codex App Server stdio 최소 실행 — 실제 CLI 호출 성공 (2026-10-03)
- [x] Codex 취소 실제 확인 — `TestCodexRealCancel` 통과 (2026-10-07)
- [x] Claude SDK bridge (TS, JSONL) 최소 실행 — 실제 SDK 호출 성공 (2026-10-03)
- [x] Claude 취소 실제 확인 — `TestClaudeRealCancel` 통과 (2026-10-07, 남은 하위 프로세스 결함 수정 후)

**빌드**
- [x] macOS `wails build` 성공
- [x] GitHub Actions로 Windows·Linux 빌드 — `.github/workflows/build.yml`, run 37649324901에서 Windows·Linux·macOS 테스트·빌드 통과(2026-10-08)
- [x] 🚪 게이트: 실제/미검증 연결 구분, 저장·취소 확인, 버전·플랫폼 제약 기록 — 통과 (미검증 3건은 ⚠️로 유지)

### M1 기본 제품 (테스트 provider 기준)
**도메인·저장**
- [x] 엔터티 스키마 14종 + FK·유일성 제약
- [x] 상태 변경 + ExecutionEvent 동일 트랜잭션
- [x] 프로젝트 범위 검증 계층 (T23)

**흐름**
- [x] 흐름 JSON 스키마 + 검증 (ID·DAG·입출력 참조·reworkTargets·분기 규칙)
- [x] WorkflowVersion 스냅샷 고정 (T13)

**엔진**
- [x] 스케줄러: ready 판정, 동시 실행 한도(앱 2·프로젝트별), 입력 manifest 고정
- [x] 완료 기준 검증 — 모델 "완료" 주장만으로 성공 금지 (T15)
- [x] 사람 task·review·approval 대기/제출
- [x] 반려·재작업: generation 증가, 영향 범위만 재실행, 최대 3회 (T05·T06)
- [x] condition·join·skipped (T09), 실패 전파 (T10)
- [x] 늦은 이벤트·stale_request·이중 완료 방지 (T11·T24)
- [x] 실행별 pause·cancel (T08)

**UI**
- [x] 3단 레이아웃 + 서비스 대시보드 (생성·전환·보관)
- [x] 조직·역할·배정 화면, 합성 지침 미리보기
- [x] 흐름 편집 기본 (React Flow: 노드·연결·담당자)
- [x] 내 할 일·승인함, 결과·기록 화면
- [x] 🚪 게이트: 6.2 예시 흐름 끝까지 실행 + 두 서비스 분리 (T01·T07) — 통과 (테스트 provider 기준)

### M2 실제 AI 실행
- [x] Codex 연결 완성: 이벤트 정규화·승인/질문 응답·사용량 — 가짜 서버 시험, 실제 흐름 시험은 게이트에서
- [x] Claude bridge 완성: canUseTool·훅·질문·취소 — 가짜 bridge·단위 시험, 실제 흐름 시험은 게이트에서
- [x] OpenAI Responses·Claude Messages API 연결 (구조화 출력) — 가짜 HTTP 서버 시험, ⚠️ 실제 API 키 시험 전
- [x] 연결·설정 화면: 탐지·버전·인증·호출 성공 분리 표시 (T04)
- [x] 도구 승인 (T12), 사용량·비용·예산 (T19) — 테스트 provider 기준, 실제 공급자 확인은 게이트에서
- [x] 재시작 시 interrupted 처리·취소 확인 (T16·T17) — 실제 앱(테스트 provider) 확인, ⚠️ 실제 공급자 취소는 게이트에서
- [x] 🚪 게이트: 실제 기획 → 승인 → 개발 → 사람 리뷰 → 검증 — 통과 (2026-10-07, 실제 Claude·Codex)

### M3 AI 설계
- [x] 설계 요청 → JSON 초안 스키마·검증 (권한·키 자동 생성 금지)
- [x] 기존 역할 재사용/신규 추가 diff, 배정 생성
- [x] review·auto 모드, 사전 허용 범위 검증 (T03)
- [x] 목표 요청 화면 (새/기존 서비스, 변경 비교)
- [x] 🚪 게이트: "게임 출시, 리뷰는 내가" → local-owner 배정 (T02)

### M4 협업
- [x] Message 7종 + AI 입력 컨텍스트 구성
- [x] 협의 작업(회의), 순환·무응답 제한 (T18) — 회의 편집 화면은 흐름 편집기 항목에서
- [x] Git worktree 분리·통합·테스트/빌드 (T14)
- [x] 흐름 편집기: 조건·분기·수정 대상 편집 완성
- [x] 🚪 게이트: 병렬 개발 통합 + 수정 회차 + 분기 합류 통과 — 통과 (2026-10-08, 테스트 provider 시험 + 실제 Claude·Codex 실행, Windows)

### M5 사무실·템플릿
- [x] Canvas 도트 사무실 + 실제 상태 매핑, 100ms 배치 반영
- [x] 접근성: 모션 줄이기·키보드·목록 대체 (T22)
- [x] 초기 템플릿 5종 (서비스 개발·게임 출시·법률·부동산·빈 흐름)
- [x] 키 제외 내보내기 (T20)
- [x] 🚪 게이트: 화면과 실제 상태 일치, 모든 템플릿 편집·실행 — 통과 (2026-10-14, macOS 실제 앱·테스트 provider)

### M6 출시 검증
**진단·프로세스**
- [x] 설치된 앱 자체 진단 `--self-check` — 저장소 저장·다시 열기, 포함된 bridge 실제 실행(probe), 테스트 AI 흐름·취소·재시작, 한글·공백 임시 폴더
- [x] Windows 하위 프로세스: 콘솔 창 숨김, Job Object로 손자 프로세스 정리 — windows-latest CI(run 38575688557) `TestCloseEndsTheJob`·`TestKillReachesOrphanedGrandchild`·`TestHideSetsNoWindow` 통과

**3 OS 설치 패키지**
- [x] Claude bridge·SDK 동봉 (OS·CPU별 Claude 실행 파일) — `scripts/stage-runner.mjs`
- [x] macOS dmg (arm64·x64), 최소 macOS 13.0 확정
- [x] Windows 설치 exe (NSIS, Linux에서 교차 빌드)
- [x] Linux deb (Ubuntu 24.04)
- [x] CI에서 3 OS 패키지 설치 → 한글·공백 경로에서 진단 통과 (T21) — run 38575688891·38581308212, 4개 패키지

**측정·안내**
- [x] 성능 측정 시나리오 기록 (서비스 2·담당자 20·노드 50·활성 AI 2) — 개발 Mac + CI 4환경, acceptance.md. ⚠️ Windows·Linux 실제 PC 미측정
- [x] 설치·실행 안내, 알려진 제한 — `docs/install.ko.md`
- [x] 서명·공증 — 사용자 결정(2026-10-14): 서명 없이 진행. 스크립트는 환경변수로 서명·공증 가능, 첫 실행 OS 허용 절차는 설치 안내에 기록
- [x] 🚪 게이트: acceptance.md에 T01~T24 증거 + 알려진 제한 정리 — 통과 (2026-10-14, 사용자 확인: 서명 없이 main 병합)


## 작업 로그

### 2026-10-03
- 현재 단계: M0 / 환경
- 구현 완료: Homebrew로 Go·Node 설치, `go install`로 Wails CLI 설치, docs 진행 파일 4종 생성
- 이번 검증과 결과: `wails doctor` SUCCESS (macOS 26.4.1 arm64)
- 미검증·알려진 제한: Windows·Linux 환경 없음
- 다음에 실행할 구체적인 작업: `wails init` React+TS 골격 생성

- 현재 단계: M0 / 프로젝트 골격
- 구현 완료: Wails React+TS 골격, `internal/*` 패키지 자리, Vitest·typecheck 스크립트, `Ping` binding + `system:ping` 이벤트
- 이번 검증과 결과: `go test ./...` 통과, `npm test`·`typecheck`·`build` 통과, `wails dev` 실행 후 브라우저에서 binding 응답과 이벤트 수신 모두 확인
- 미검증·알려진 제한: Wails dev 브라우저 모드의 오버레이 스크립트 예외(앱 동작과 무관), macOS 링크 경고(아래 environment.md)
- 마지막 관련 코드/테스트: `app.go`, `app_test.go`, `frontend/src/App.test.tsx`
- 다음에 실행할 구체적인 작업: SQLite(modernc) 연결과 migration

- 현재 단계: M0 / 저장·비밀정보
- 구현 완료: `internal/storage` (modernc SQLite, WAL·foreign_keys, 번호형 embed migration, 단일 writer 트랜잭션, 허용 키 설정), `internal/secrets` (OS 키체인 probe 후 사용, 실패 시 세션 메모리, DB에는 `secret://` ref만), App bindings `SystemStatus`·`GetSettings`·`SetSetting`
- 이번 검증과 결과: `go test -race` 통과(재오픈 복원, 롤백, 동시 쓰기 50건, 한글·공백 경로), 실제 macOS Keychain 저장·조회·삭제 통과(`AGENT_OFFICE_KEYRING_IT=1`), `wails dev` 강제 종료 후 재시작 시 설정 복원 확인
- 미검증·알려진 제한: Windows Credential Manager·Linux Secret Service 미검증
- 마지막 관련 코드/테스트: `internal/storage/*_test.go`, `internal/secrets/secrets_test.go`, `app_test.go`
- 다음에 실행할 구체적인 작업: Provider 공통 인터페이스 정의

- 현재 단계: M0 / AI 최소 실행
- 구현 완료: `internal/providers` 공통 계약(정규화 이벤트, 단일 completed 보장), 테스트 provider + `tests/fixtures/providers/*.jsonl`, Codex App Server 어댑터(JSON-RPC stdio, 승인·질문·interrupt, 미지원 요청 거절), Claude bridge(`runners/claude`, Agent SDK `query`·`canUseTool`·abort, `settingSources: []` 격리) + Go `ClaudeBridge`, 하위 프로세스 그룹 종료
- 이번 검증과 결과: `go test -race -count=3 ./internal/providers/` 통과(가짜 Codex 서버·가짜 bridge를 실제 하위 프로세스로 실행, 취소 시 손자 프로세스까지 종료 확인), `runners/claude` `npm test` 5건 통과
- 미검증·알려진 제한: 실제 Codex·Claude 호출 미실행(사용자 계정 사용 승인 필요). Codex·Claude 둘 다 로컬 CLI 로그인 상태는 확인됨. Windows 프로세스 트리 종료는 taskkill 기반, 미시험. Claude bridge는 질문(question) 기능 미지원
- 마지막 관련 코드/테스트: `internal/providers/{provider,testprovider,codex,claude,process}.go`, `runners/claude/src/bridge.ts`
- 다음에 실행할 구체적인 작업: macOS `wails build`, GitHub Actions Windows·Linux 빌드

- 현재 단계: M0 / 빌드
- 구현 완료: `wails build` macOS arm64 앱, `.github/workflows/build.yml` (Ubuntu 24.04 `webkit2_41`·Windows·macOS 매트릭스: frontend·bridge·Go 테스트 후 Wails 빌드, 산출물 업로드)
- 이번 검증과 결과: macOS arm64 `.app` 12MB, 15초 빌드. 패키지 실행 시 한글·공백 데이터 경로에 DB 생성·migration 0001 적용 확인. workflow YAML 문법 확인
- 미검증·알려진 제한: Windows·Linux 빌드는 CI 미실행. macOS x64·서명·공증 미시험
- 마지막 관련 코드/테스트: `.github/workflows/build.yml`
- 다음에 실행할 구체적인 작업: M0 게이트 보고 — 실제 공급자 시험·CI 실행 여부 사용자 확인

- 현재 단계: M0 게이트
- 구현 완료: M0 전 항목 구현
- 이번 검증과 결과: 실제 Codex(codex-cli 0.159.2, 모델 gpt-6.1-sol) 1턴 성공 7초, 비용 미보고(null). 실제 Claude bridge(SDK 0.3.288, 모델 claude-opus-5-5) 1턴 성공 5초, 보고 비용 $0.0485
- 미검증·알려진 제한: 실제 공급자 취소, Windows·Linux CI 빌드(사용자 결정으로 push 보류)
- 다음에 실행할 구체적인 작업: 사용자 확인 후 M1 도메인·저장 — 엔터티 스키마 migration 0002

### 2026-10-03 (M1)
- 현재 단계: M1 / 도메인·저장 (브랜치 `feat/m1-core`)
- 구현 완료: migration 0002 엔터티 14종(프로젝트 소속 행은 `(id, project_id)` 복합 FK로 다른 프로젝트 참조를 DB가 거절), 기본 회사 `org-default`, 승인 결정 1회(`decision IS NULL` 조건 갱신, 업무 승인은 시도당 1건·도구 승인은 request_key별), `DB.Change`(상태+이벤트 한 트랜잭션, 커밋 후 순서대로 발행), `CheckScope`/`CheckScopeTx`, `NewID`
- 이번 검증과 결과: `go test -race ./internal/storage/` 통과 — 다른 프로젝트 참조 7종 거절, 중복·CHECK, 롤백 시 저장·발행 없음, 동시 40건 발행 순서 유지, 범위 검사(SQL 주입 문자열 포함)
- 미검증·알려진 제한: 기존 v1 DB에서 v2로 올리는 경로는 신규 DB 재오픈 시험으로만 확인
- 마지막 관련 코드/테스트: `internal/storage/{migrations/0002_core_entities.sql,events.go,scope.go}`, `*_test.go`
- 다음에 실행할 구체적인 작업: 흐름 JSON 스키마와 검증기 (`internal/domain`)

- 현재 단계: M1 / 흐름
- 구현 완료: `internal/domain` 흐름 타입·엄격 파서(unknown field 거절)·구조 검증(분기는 합류에서 만남, 중첩 분기·분기 밖 의존·모호한 필수 입력 거절)·담당자 검증(SevError=버전 불가, SevRun=실행 불가), 엔터티 타입·지침 합성. `storage` 역할(순환 거절)·프로젝트(보관)·담당자(사람은 local-owner)·연결·흐름 초안(revision 충돌 감지)·`ConfirmVersion`(흐름+담당자+합성 지침+정책 스냅샷). `internal/testenv` 시험용 프로젝트 구성
- 이번 검증과 결과: `go test -race ./internal/...` 통과. 흐름 오류 28종, T13 스냅샷 고정, T04 연결 없는 AI는 버전 가능·실행 불가
- 미검증·알려진 제한: 결과 JSON schema 자체의 검증은 엔진 완료 검증 항목에서 구현
- 마지막 관련 코드/테스트: `internal/domain/{workflow,validate,entities}.go`, `internal/storage/repo_*.go`, `repo_test.go`
- 다음에 실행할 구체적인 작업: 엔진 스케줄러 (`internal/engine`)

- 현재 단계: M1 / 엔진
- 구현 완료: `internal/engine` — 스케줄러(DB 기준, 앱 2·프로젝트 2 동시 실행, 입력 manifest 고정, 시도 생성 시 트랜잭션 안에서 재확인), AI 시도 실행(이벤트 저장, message_delta는 저장하지 않고 화면용 Ephemeral로 전달), 완료 검증(필수 결과·심볼릭 링크 거절·형식·JSON schema(외부 $ref 금지)·검증 명령은 최소 환경변수), 사람 task·review·approval(제출 검증 실패 시 단계 유지), 반려·재작업(generation·회차, superseded·stale, 수정 의견 전달, 기본 3회 한도), 조건·합류·skipped, 늦은 이벤트(provider.late)·stale_request·이중 클릭, 일시 정지·재개·취소·재시도, 시작 시 복구(interrupted). `superseded` 시도 상태 추가(0002 직접 수정, 실사용 DB 없음 확인)
- 이번 검증과 결과: `go test -race -count=8 ./internal/engine/` 통과 (테스트 21건)
- 미검증·알려진 제한: 예산 확인은 M2(T19). 재작업 중인 공급자 질문·도구 승인 대기 프로세스도 동시 실행 슬롯을 차지함. 사람 업무 제출은 텍스트만(파일 첨부는 UI 항목에서)
- 마지막 관련 코드/테스트: `internal/engine/*.go`, `*_test.go`
- 다음에 실행할 구체적인 작업: UI — 3단 레이아웃과 서비스 대시보드, App bindings

- 현재 단계: M1 / UI · 게이트
- 구현 완료: App bindings 40개(모두 프로젝트 범위 검사, 오류 한국어화, 검증 문제는 결과 구조체로 반환), 저장 이벤트 즉시 전달·스트리밍 글자 100ms 묶음 전달, 내장 시작 흐름(빈 흐름·서비스 개발 예시), 엔진 조회(내 할 일·대시보드·산출물 읽기+해시 확인). 화면: 3단 레이아웃(서비스 목록/본문/상세), 전체 서비스 대시보드(생성·전환·보관), 회사 조직(역할 계층), 담당자(AI·사람, 테스트 연결, 합성 지침 미리보기), 흐름 편집기(React Flow 노드·연결·삭제, 순환 즉시 거절, 노드 편집 패널, 키보드용 업무 목록, 저장·검증·버전 확정·실행), 실행 기록(진행·일시 정지·취소·재시도·결과 보기), 내 할 일(승인·보류·반려, 리뷰 통과·수정 요청, 작업 제출, 도구 승인, 질문 답변), 설정. 문구는 `i18n.ts`에 분리
- 이번 검증과 결과: `go test -race ./...` 통과(바인딩 수준 두 서비스 종단 시험 포함), 프론트엔드 테스트 16건·typecheck·build 통과. 실제 앱(`wails dev`, 새 데이터 폴더)에서 확인: 서비스 생성·역할·담당자·흐름 편집기 담당자 지정·버전 확정·실행 → 두 서비스 승인 → 게임은 백엔드만 수정 요청 후 재리뷰 통과(프론트엔드 v1 유지, 백엔드 v2) → 두 서비스 완료, 서비스 간 실행·산출물 접근 거절, 이벤트 섞임 0건, 앱 재시작 후 기록과 마지막 서비스 복원
- 미검증·알려진 제한: 반복 설정(역할 5개, 담당자 일부, 두 번째 서비스 구성)은 화면이 쓰는 같은 bindings를 브라우저 콘솔에서 호출해 진행. 실제 AI 연결로의 실행은 M2. 조건 분기 편집 UI는 M4. 노드 위치는 저장하지 않고 자동 배치
- 마지막 관련 코드/테스트: `app.go`, `bindings_test.go`, `frontend/src/**`, `internal/engine/inbox.go`, `internal/templates`
- 다음에 실행할 구체적인 작업: M1 게이트 보고 후 사용자 확인 → M2 Codex 연결 완성

- 현재 단계: M1 검토 결함 수정 (M2 착수 전)
- 구현 완료: 외부 검토 6건 수정 — ① 공급자 시작 실패 시 오류 변수 가림으로 인한 panic → 업무 실패로 처리, 스케줄·이벤트 처리에 panic 안전망 추가 ② 사람 리뷰 통과에 전체 완료 기준(모든 필수 결과·검증 명령) 적용, 리뷰 단계의 추가 결과 제출 지원(수정 요청은 보고서만) ③ 산출물·결과 읽기 경로를 완전 해석해 데이터 폴더 아래 심볼릭 링크 경로 거절 ④ 데이터 폴더 잠금 파일(`agent-office.db.lock`), DB당 엔진 1개(ClaimEngine), Wails 단일 인스턴스 옵션, 사용 중일 때 안내 화면 ⑤ 흐름 편집기 저장 실패 시 버전 확정 중단 ⑥ 승인 보류 후에도 승인·반려 버튼 유지
- 이번 검증과 결과: 수정 전 회귀 테스트로 ①③⑤⑥ 실패 재현(①은 nil pointer panic) 후 수정. `go test -race ./...` 통과, 엔진 `-count=2` 통과, 프론트엔드 20건·typecheck·build 통과, Windows·Linux 교차 vet 통과. 빌드한 앱을 같은 데이터 폴더로 두 번 실행 시 두 번째는 즉시 종료되고 1개만 남음
- 미검증·알려진 제한: Windows LockFileEx·단일 인스턴스는 미시험. 기존 `TestRecoverMarksInterrupted`는 첫 엔진이 살아 있는 상태에서 둘째 엔진을 띄워 잘못된 동작을 정상으로 고정하고 있었으므로 엔진 정지 후 복구하는 `TestRecoverAfterEngineStopped`로 교체
- 마지막 관련 코드/테스트: `internal/engine/{ai,human,verify,engine,schedule}.go`, `internal/engine/regress_test.go`, `verify_internal_test.go`, `internal/storage/{storage,lock_*}.go`, `frontend/src/views/{WorkflowEditor,Inbox}.tsx`
- 다음에 실행할 구체적인 작업: 사용자 확인 후 M2 Codex 연결 완성

### 2026-10-07 (M2)
- 현재 단계: M2 / 공급자 연결 (브랜치 `feat/m2-real-ai`)
- 구현 완료: 결과 폴더만 추가 쓰기 허용(Codex `sandboxPolicy.writableRoots`, Claude `additionalDirectories`), 검증 통과 결과를 `projects/<id>/artifacts/`로 읽기 전용 복사·해시 재확인(고정), Claude 인증 방식(API 키는 해당 프로세스에만 환경변수로 전달, 개인용 로그인 모드는 상속된 키 제거), Claude AskUserQuestion → 내 할 일 질문 연결, PreToolUse 쓰기 경로 훅(작업 폴더·결과 폴더 밖 파일 쓰기 거부, 심볼릭 링크 해석), 모델 API 공급자(Claude Messages: 구조화 출력 + `fallbacks: default`, 기본 모델 claude-opus-5-5 / OpenAI Responses: strict JSON schema, `store: false`, 모델 지정 필수), 단가 설정 시에만 비용 계산
- 이번 검증과 결과: `go test -race ./...` 통과(가짜 Codex의 writableRoots 확인, Claude 인증 환경 확인, 모델 API 가짜 HTTP 서버 5건), bridge `npm test` 9건 통과
- 미검증·알려진 제한: Codex는 이 PC의 CLI 로그인만 지원(API 키 방식은 키를 Codex 인증 파일에 저장하므로 제외). Bash 명령은 경로를 해석하지 않으므로 사람 승인에 의존. 실제 API 키 시험 없음
- 다음에 실행할 구체적인 작업: 연결·설정 화면(탐지·버전·인증·호출 시험 분리 표시, API 키 입력)

- 현재 단계: M2 / 연결·설정 화면
- 구현 완료: `internal/connect`(실행 파일 탐지: PATH + Homebrew·npm 등 고정 경로, Claude 실행 프로그램 탐지, 단계별 확인 실행 파일→버전→인증→실제 호출), 바인딩(연결 저장 시 확인 초기화, API 키 저장·삭제는 키체인에만, 무료 확인, "pong" 실제 호출 시험 성공 시에만 사용 가능 기록, 시험 중 도구·질문 요청 자동 거절), 설정 화면 AI 연결 관리(키 입력 후 다시 표시하지 않음, 실제 호출은 두 번 눌러 확인, 개인용 Claude 로그인 선택 시 안내 문구)
- 이번 검증과 결과: `go test -race ./...` 통과(가짜 CLI로 단계 확인, 가짜 Claude API로 키 저장→확인→사용 가능→설정 변경 시 초기화, 키가 목록·DB·오류에 나오지 않음), 프론트엔드 22건 통과
- 미검증·알려진 제한: 실제 Codex·Claude 연결 시험은 사용자 승인 후 게이트에서
- 다음에 실행할 구체적인 작업: 사용량·비용·예산 (T19)

- 현재 단계: M2 / 사용량·비용·예산
- 구현 완료: 시도별 마지막 보고 사용량을 서비스 단위로 합산(비용 미보고 시도는 별도 집계, 0원으로 표시하지 않음), 서비스 예산(토큰·보고된 비용) 초과 시 새 AI 업무만 보류하고 실행을 '사람 대기'로 표시·`budget.held` 기록·내 할 일에 '예산 한도' 항목, 예산 상향 시 즉시 재개. 서비스 개요에 사용량·예산 입력, 비용 미보고 공급자는 토큰 예산 안내
- 이번 검증과 결과: `TestBudgetHoldsNewAIWork`, `TestUsageUnknownCost` 포함 `go test -race ./...` 통과, 프론트엔드 22건 통과
- 미검증·알려진 제한: 진행 중인 요청은 한도와 무관하게 끝까지 진행(명세대로 절대 상한 아님)
- 다음에 실행할 구체적인 작업: 재시작 시 interrupted 처리·취소의 실제 앱 시험(T16·T17)

- 현재 단계: M2 / 재시작·취소 실제 앱 시험
- 구현 완료: 내장 테스트 연결에 `auto-slow`(20초 후 결과, 즉시 취소 가능) 시나리오 추가. 대시보드가 불러오기 전에 새 서비스 양식을 여는 버그, 실행 기록 회차 칸 앞 '·' 표시 버그 수정
- 이번 검증과 결과: 실제 앱(`wails dev`, 새 데이터 폴더)에서 기획 AI(auto-slow) 실행 중 앱 프로세스를 `kill -9`로 강제 종료 → DB에 running으로 남음 → 같은 데이터 폴더로 재시작 시 잠금 정상 획득, 기획은 자동 재실행 없이 interrupted(이유 표시), 대시보드에 '막힘 1' → '다시 시도'로 시도 2 실행 → 실행 취소 시 2초 안에 실행·기획 모두 '취소됨', 되돌리지 않았다는 안내 표시. 프론트엔드 23건·Go 전체 통과
- 미검증·알려진 제한: 실제 Codex·Claude 프로세스 취소(T17 실기)는 게이트에서 사용자 승인 후
- 다음에 실행할 구체적인 작업: M2 게이트 — 실제 AI로 기획 → 승인 → 개발 → 사람 리뷰 → 검증 (사용자 승인 필요)

- 현재 단계: M2 게이트
- 구현 완료: 서비스 작업 폴더 설정(절대 경로·존재하는 폴더만), Claude bridge — 작업·결과 폴더 안 파일 쓰기는 자동 허용(쓰기 경로 훅과 같은 판정, Bash 등은 계속 승인), 승인 표시 500자 제한, 공급자 주 프로세스가 스스로 끝나도 프로세스 그룹 정리
- 이번 검증과 결과 (실제 앱 `wails dev`, 새 데이터 폴더, 작업 폴더는 한글·공백 경로):
  - 연결: Codex(codex-cli 0.160.0, ChatGPT 로그인, 모델 gpt-6.1-sol)·Claude(Agent SDK, 개인용 claude.ai 로그인, claude-opus-5-5) 모두 실행 파일→버전→인증→실제 호출 4단계 통과, '사용 가능'
  - 흐름 "슬러그 함수 개발": 기획(Claude) → 기획 승인(나) → 개발(Codex: slug.py·test_slug.py 작성, 결과 폴더 쓰기 승인 요청 없음, 앱 검증 명령 unittest 8개 통과) → 코드 리뷰(나, 코드·테스트 직접 확인 후 통과) → 검증(Claude: 기준별 근거 JSON 보고, 검증 명령 통과) → 실행 완료
  - 결과는 artifacts/에 읽기 전용 고정, 해시 일치. 사용량 기록(Codex 비용 미보고는 별도 표시)
  - 도구 승인 2건: 수정 전 Claude 결과 파일 쓰기(→ 수정), Claude의 Bash(ls·cat·unittest, 사람이 허용)
  - 실제 취소: Codex 즉시 cancelled·남은 프로세스 없음 / Claude는 처음에 bridge 종료 후 SDK가 띄운 프로세스가 몇 초 남는 결함 발견 → 가짜 bridge 재현 테스트 작성 후 수정 → 재시험 통과
- 미검증·알려진 제한: Windows는 주 프로세스 종료 후 taskkill /T로 하위 트리를 찾을 수 없어 Job Object 필요(M6). 실제 API 키(Claude·OpenAI API) 시험 없음. 브라우저 자동화의 좌표 클릭이 간헐적으로 버튼에 닿지 않아 일부 조작은 요소 참조·JS 클릭으로 진행(앱 동작은 정상 확인)
- 마지막 관련 코드/테스트: `runners/claude/src/bridge.ts`, `internal/providers/{process,claude}.go`, `real_cancel_test.go`, `codex_unix_test.go`
- 다음에 실행할 구체적인 작업: M2 게이트 보고 후 사용자 확인 → M3 AI 설계

### 2026-10-07 (M3)
- 현재 단계: M3 / 설계 백엔드 (브랜치 `feat/m3-ai-design`)
- 구현 완료: migration 0003(서비스별 auto 허용 범위, 설계 요청 기록; v2→v3 업그레이드 시험), `internal/design` — 설계안 형식(엄격 파싱, 도구·권한·키 필드 불가), 검증·정규화(같은 이름 역할은 재사용, 사람은 local-owner, 쓸 수 없는 연결은 비우고 부족 항목으로 표시, 사람이 맡겠다고 한 업무가 실제 사람 업무인지 코드로 확인, 흐름은 수동 흐름과 같은 검증), 변경 비교(재사용·신규 역할, 기존 역할 수정 제안은 표시만, 담당자, 업무, 부족 항목), 설계 AI 실행(도구 요청 거절·질문 자동 응답, 10분 제한), 한 트랜잭션 적용(`ApplyDesign`), auto 모드 사전 허용 범위 검사(시작 가능·예산 지정·허용 연결·부족 항목 없음) 후 적용→버전 확정→시작, 이중 적용 방지
- 이번 검증과 결과: `go test -race ./...` 통과 — T02(리뷰 local-owner 배정, 기존 역할 재사용), T03(auto 자동 시작 후 사람 승인 대기), 허용 범위 밖 auto는 아무것도 만들지 않음, 잘못된 설계안 실패 처리
- 미검증·알려진 제한: 실제 설계 AI 호출은 게이트에서(사용자 승인 필요)
- 다음에 실행할 구체적인 작업: 목표 요청 화면과 bindings

- 현재 단계: M3 / 목표 요청 화면
- 구현 완료: bindings(설계 시작·목록·조회(준비된 설계는 현재 조직·연결 기준 재검사, auto 시작 불가 이유 포함)·적용·버리기, 서비스 auto 허용 연결 설정), 설계 AI는 앱 종료 시 함께 취소. 화면: '목표 요청' 메뉴 — 목표·대상(새/기존)·내가 맡을 업무·모드(auto는 예산·허용 연결)·설계 연결 선택, 실행은 두 번 눌러 확인, 설계 중 2초마다 갱신, 설계안 보기(재사용·새 역할, 기존 역할 수정 제안은 '자동으로 적용되지 않음', 담당자·연결, 업무별 담당·사람 표시, 부족 항목, 검증 문제, auto 시작 불가 이유), 적용하고 편집하기→흐름 편집기 / 적용하고 자동 시작→실행 기록 / 버리기. 서비스 개요에 자동 실행 허용 범위
- 이번 검증과 결과: Go 전체(`TestDesignBindings` 포함)·프론트엔드 26건·build 통과
- 다음에 실행할 구체적인 작업: M3 게이트 — 실제 설계 AI로 "게임 출시, 리뷰는 내가" (사용자 승인 필요)

### 2026-10-08 (M3 게이트 중 수정)
- 현재 단계: M3 게이트 (실제 Codex 설계)
- 구현 완료: ① 설계 프롬프트에 실제 결과 파일 경로를 넣음(CLI 에이전트는 프롬프트만 보므로 경로가 없으면 파일을 쓰지 못함 — 첫 실제 설계가 이 결함으로 실패), 응답 텍스트의 ```json 코드 블록도 설계안으로 인정, 실패 오류에 마지막 응답 일부 기록 ② 앱이 종료되면 '설계 중'으로 영원히 남던 설계 요청을 시작 시 '실패(앱 종료로 중단)'로 정리 ③ 설계 AI에 파일 읽기·명령 실행이 필요 없다고 명시
- 이번 검증과 결과: 재현 테스트(`TestRunTellsAgentWhereToWrite`, `TestRunAcceptsFencedJSONReply`, `TestRecoverMarksDraftingFailed`) 수정 전 실패 확인 후 통과. 실제 앱 재시작 시 멈춰 있던 설계가 실패로 정리됨 확인
- 진단 기록: 두 번째 실제 설계가 14분간 끝나지 않아 앱에 SIGQUIT을 보내 고루틴 덤프를 확보 — 설계 루프는 정상 동작 중이었고, Mac 잠자기로 Go 단조 시계가 멈춰 10분 제한이 아직 도달하지 않은 상태로 판단. 이 진단으로 앱이 종료되며 결함 ②를 발견
- 추가 수정 ④: 세 번째 실제 설계가 `notes`를 문자열 목록으로 보내 실패 → 표시용 메모는 목록도 받아 줄바꿈으로 합침(`Text`), 형식 오류로 실패한 설계도 원래 답변을 보관하고 '저장된 답변 다시 검사 (AI 호출 없음)' 버튼 추가 ⑤ 설계가 끝나도 요청 기록 목록이 '설계 중'으로 남던 화면 문제 → 상세 상태가 바뀌면 목록 갱신 (`Design.test.tsx` 수정 전 실패 확인)
- 게이트 결과(2026-10-08, 실제 Codex 설계 4회 호출 — 1~3회는 위 결함으로 실패): 4회째 설계안 '검토 대기', 기존 역할 4개 모두 재사용, '코드 리뷰' → 사람(local-owner), AI 담당자는 사용 가능한 연결(내 Claude·내 Codex)만 사용. '적용하고 편집하기' → 새 서비스 '톡톡' 생성, 흐름 편집기에서 버전 1 확정. DB 확인: 역할 이름별 1개(중복 없음), 설계 요청 상태 applied. 배포 위치·절차가 없어 '부족한 항목'으로 실행 가능(canStart)은 false — 의도대로 실행 전 보류
- push: `gh` 로그인(`workflow` 권한)으로 `feat/m3-ai-design` push. 첫 CI(run 37646913610)에서 Windows만 `TestArtifactsAreFrozenCopies` 실패 — 테스트가 경로 끝을 `"/out"` 문자열로 비교한 결함(엔진은 정상) → `filepath.Base`로 수정 후 run 37649324901에서 3 OS 모두 테스트·빌드 통과, 빌드 산출물 3개 업로드
- 다음에 실행할 구체적인 작업: M3 게이트 보고 후 사용자 확인 → M4 협업

### 2026-10-08 (M4)
- 현재 단계: M4 / 메시지·컨텍스트 (브랜치 `feat/m4-collab`, 이번부터 Windows 11 PC에서 개발)
- 구현 완료: `internal/engine/messages.go` — 메시지 공통 저장(`addMessage`, 메시지마다 `message.<kind>` 이벤트), 업무 성공 시 그 결과를 입력으로 쓰는 업무마다 handoff(정확한 결과 버전 + AI 마지막 응답/사람 리뷰 의견), 리뷰 업무 시작 시 review_request(고정된 입력 버전), 반려 decision도 같은 경로로 저장. AI 입력 컨텍스트 `## 관련 대화·결정`: 고정된 입력 버전의 전달 메모, 같은 실행에서 이 업무가 이미 받은 질문·답변, 사용자가 남긴 제안·결정 — 항목당 1500자·전체 8000자 제한, 생략 시 안내, 원본 참조(메시지·결과 버전) 표기. 바인딩 `RunMessages`·`PostNote`(proposal/decision, 프로젝트·업무 확인, 끝난 실행 거절). 실행 기록 화면에 '대화·결정' 목록과 메모 입력
- 이번 검증과 결과: `go test ./...` 통과(Windows, race 없음 — 이 PC에 cgo용 gcc 없음). 새 시험 `TestHandoffNotesReachDownstreamPrompts`, `TestReworkedStepRemembersAnswers`, `TestPostNoteReachesNextAttempt`(다른 서비스 실행에 메모 거절 포함), `TestWriteContextIsBounded`. 프론트엔드 29건(`Runs.test.tsx` 추가)·typecheck 통과
- 미검증·알려진 제한: 이미 진행 중인 시도에는 메모가 전달되지 않음(다음 시도부터). Windows에서 `TestClaudeCancel/cancel-ignored`가 전체 병렬 실행 중 1회 시간 초과(단독 3회 통과) — 부하 시 taskkill 지연으로 보임, M6 Job Object와 함께 확인
- 마지막 관련 코드/테스트: `internal/engine/messages.go`, `messages_test.go`, `frontend/src/views/Runs.tsx`
- 다음에 실행할 구체적인 작업: AI 간 질문 전달·회의(협의 작업)·순환/무응답 제한(T18)

- 현재 단계: M4 / AI 간 질문·회의·T18
- 구현 완료: ① AI 간 질문 — AI 업무 프롬프트에 '다른 담당자에게 묻기'(같은 버전의 다른 AI 담당자 목록, 질문 기능 지원 공급자만). 질문이 `@담당자ID`로 시작하면 그 AI가 읽기 전용 보조 세션으로 답하고(도구 요청 자동 거절, 보조 세션의 질문엔 고정 답변이라 연쇄 질문 없음), 묻는 업무는 사람 대기 없이 계속 진행. 답변 대기열 1개. 제한: 시도당 3회, 같은 두 담당자 사이 실행당 3회, 응답 5분, 연결 없음·예산 보류 — 넘으면 escalation 메시지와 함께 사용자 '내 할 일'로 넘김(넘긴 이유 표시), 사람 답변 후 계속. AI에게 보낸(넘겨지지 않은) 질문에는 사람이 답할 수 없음 ② 회의 — 작업 업무의 `meeting: {participants, maxRounds}`(기본 3, 최대 10). 참여자(AI만)가 라운드마다 읽기 전용 세션에서 `{"opinion","agree"}` 의견을 내고(proposal 메시지, 라운드·동의 표시), 모두 동의하면 조기 종료. 이후 업무 담당자가 결정: AI면 모든 의견이 컨텍스트에 들어간 채 결과 작성·일반 완료 검증, 사람이면 '내 할 일'에 의견과 함께 작업 표시. 회의 참여자도 버전 스냅샷에 포함 ③ 공통 — 실행 중 세션 교체·취소 가능한 구조(`activeAttempt`), 보조 세션 사용량은 phase별로 합산, `deliverAnswer`로 사람·AI 답변 경로 통일, Claude bridge `readOnlyCwd`(작업 폴더 쓰기 차단, 허용 폴더만). 내 할 일에 '관련 대화·결정'과 넘긴 이유 표시
- 이번 검증과 결과: `go test ./...` 캐시 없이 4회 통과(Windows). 새 시험 `TestAIQuestionAnsweredByAnotherAI`, `TestAIQuestionEscalatesWhenUnanswered`, `TestAIQuestionLoopIsCapped`, `TestMeetingRunsRoundsThenAIDecides`, `TestMeetingStopsWhenAllAgree`, `TestMeetingDecidedByPerson`, `TestMeetingCancelled`, `TestMeetingValidation`. bridge 시험 11건 중 10건 통과 — 실패 1건은 기존 심볼릭 링크 시험으로 이 PC에 심볼릭 링크 생성 권한이 없어 EPERM(CI Windows에서는 통과하던 시험). 프론트엔드 30건·typecheck 통과
- 수정: Windows `taskkill /T`가 부하 시 몇 초 걸려 취소가 늦어지던 문제 — 2초 안에 끝나지 않으면 주 프로세스를 직접 종료(트리 정리는 계속). 이후 `TestClaudeCancel` 시간 초과 재발 없음
- 미검증·알려진 제한: 실제 Codex·Claude가 `@담당자ID` 형식을 지키는지는 실제 공급자 시험 전. 회의 참여자는 AI만(사람은 결정 담당자로). 합의 실패 시 별도 사용자 선택 없이 결정 담당자가 결정(라운드 제한이 반복 방지)
- 마지막 관련 코드/테스트: `internal/engine/{consult,meeting}.go`, `collab_test.go`, `internal/domain/{workflow,validate}.go`, `runners/claude/src/bridge.ts`
- 다음에 실행할 구체적인 작업: Git worktree 분리·통합·테스트/빌드 (T14)

- 현재 단계: M4 / Git worktree (T14)
- 구현 완료: `internal/workspace` Git 래퍼(인수 분리 실행, 터미널 질문·사용자 훅·서명 끔, 앱 작성자 정보는 환경변수로만 — 사용자 git 설정 변경 없음). migration 0004(workspaces에 kind·repo·subdir·start/commit·충돌·남은 병합). 실행 시작 시 저장소 결정: 작업 폴더가 Git 저장소면 그 HEAD를 기준 커밋으로 고정(하위 폴더면 그 위치에서 작업, 미커밋 변경은 안내만 하고 사용·변경하지 않음), 작업 폴더가 없으면 서비스별 내부 저장소(`projects/<id>/repo`, 빈 첫 커밋), Git이 없거나 저장소가 아니면 공유 폴더 + 코드 업무 한 번에 하나. 코드 업무(`code_change` 결과)는 시도마다 자기 브랜치 worktree(`<data>/wt/…`, 브랜치 `agent-office/<실행>/<업무>-g<세대>-a<시도>`): 시작점은 같은 업무의 마지막 커밋(재작업·재시도는 이어서) 또는 기준 커밋, 그 위에 상위 코드 업무 커밋들을 병합(다른 커밋에 포함된 것은 제외). 충돌은 그대로 남겨 담당자에게 파일 목록과 함께 알리고, 끝나면 앱이 스테이징·충돌 표시 검사·커밋 → `code_change` 결과를 Git에서 작성(기준·시작·커밋·브랜치·변경 목록·통계·diff 200KB, 모델이 쓴 summary·tests는 보존). 검증 명령은 그 worktree에서 실행. 코드가 아닌 업무는 최신 상위 코드의 읽기 전용 확인용 checkout(공급자 read-only). 사람 작업도 같은 방식(사람의 코드 작업은 worktree에서 고친 뒤 제출하면 앱이 커밋, 리뷰는 확인용 checkout 경로 제공). 실행이 끝나면(완료·취소) 확인용은 지우고 코드 worktree는 깨끗할 때만 지움, 브랜치는 유지. AI 시작은 스케줄러 잠금 밖에서 진행(Git 준비가 다른 업무를 막지 않게). 화면: 실행 기록에 저장소 안내·업무별 브랜치@커밋·충돌, 내 할 일에 작업 공간 경로·충돌, 결과 보기에서 코드 변경 파일 목록·diff
- 이번 검증과 결과: `go test -count=1 ./...` 통과(Windows), linux·darwin `go vet` 통과. 새 시험 `TestWorktreesMergeAndConflict`(한글·공백 경로), `TestParallelCodeStepsIntegrateAndBuild`(T14: 별도 worktree 동시 작업 → 통합 → 실제 `go build ./...`, 서비스 저장소 작업 트리·HEAD 불변, 끝나면 worktree 정리·브랜치 유지), `TestCodeReworkContinuesFromPreviousCommit`(수정 요청 시 이전 커밋에서 이어서, 프론트엔드 재실행 없음, 통합이 새 커밋 반영), `TestIntegrationConflictMustBeResolved`(충돌 파일 안내 → 미해결이면 실패 → 해결 후 재시도 성공), `TestUserRepositoryIsLeftAlone`(미커밋 변경·추적 안 하는 파일 그대로), `TestSharedFolderRunsCodeStepsOneAtATime`. 프론트엔드 33건 통과
- 수정: 충돌 파일을 고치기만 하고 `git add`하지 않으면 계속 미해결로 판정되던 문제 → 앱이 스테이징한 뒤 충돌 표시 유무로 판정. 검증 명령 환경에 LOCALAPPDATA·APPDATA·GOPATH 등 도구 폴더 변수 추가(Windows에서 `go build`가 캐시 폴더를 못 찾던 문제)
- 미검증·알려진 제한: 이 PC는 git 명령 1회에 약 0.3초가 걸려 코드 업무마다 수 초가 추가됨(엔진 시험 150초). 큰 저장소는 업무마다 checkout이 생겨 디스크·시간이 듦. 실행이 실패 상태로 남으면 worktree가 정리되지 않음(취소하면 정리). 저장소 반영은 브랜치를 사람이 직접 병합(앱은 사용자 브랜치를 바꾸지 않음). 3개 이상 갈라진 변경이 연속 충돌하면 두 번째 충돌에서 실패 후 재시도 필요. 이전 버전 동작이던 Git 없는 공유 폴더에서는 코드 업무가 이제 하나씩 실행됨(시험 1건 조정)
- 마지막 관련 코드/테스트: `internal/workspace/git.go`, `internal/engine/workspaces.go`, `worktree_test.go`, `internal/storage/migrations/0004_workspaces.sql`
- 다음에 실행할 구체적인 작업: 흐름 편집기 — 조건·분기·수정 대상·회의·검증 명령 편집

- 현재 단계: M4 / 흐름 편집기
- 구현 완료: 조건 업무 편집 — 기준 결과(필수 json·report 결과만), 필드 경로, 규칙 목록(같음·다름·목록 중 하나·값이 있음, 값은 true·숫자·목록은 그대로 그 밖은 글자), 규칙별 대상(조건 바로 뒤 업무, 합류면 빈 분기), 기본 경로, 합류 업무(하위 합류만). '분기 구조 만들기'(분기 업무 1개 + 기본 경로를 받는 합류), '새 분기 업무와 규칙 추가'. 그래프 연결선에 분기 규칙 라벨, 수정 요청 대상은 빨간 점선(선택·삭제 불가). 작업 업무의 회의 설정(참여 AI — 결정 담당자·사람 제외, 최대 라운드), 작업·리뷰의 검증 명령(실행 파일·인수 줄 단위·제한 시간), 제한 시간·최대 수정 회차. 업무 삭제 시 분기 참조 정리. 업무 목록 표에 '설정' 열(분기·회의·수정 대상·검증 명령)
- 이번 검증과 결과: 프론트엔드 40건(`NodeForm.test.tsx` 3건, `workflowModel.test.ts` 분기 4건 추가)·typecheck·build 통과. Go `TestEditorBranchScaffoldIsValid`(편집기가 만드는 분기 모양이 검증기 통과)
- 미검증·알려진 제한: 실제 앱 화면(React Flow 그래프 라벨·점선)은 게이트에서 확인. 결과 JSON schema 편집 화면은 없음(흐름 JSON에서만)
- 마지막 관련 코드/테스트: `frontend/src/views/WorkflowEditor.tsx`, `frontend/src/workflowModel.ts`, `NodeForm.test.tsx`
- 다음에 실행할 구체적인 작업: M4 게이트 — 병렬 개발 통합 + 수정 회차 + 분기 합류

- 현재 단계: M4 게이트
- 구현 완료: 게이트 흐름 `tests/fixtures/workflows/m4-gate.json`(기획 → 승인 → 법률 검토 필요 여부 분기 → 합류 → API 계약 회의 → 백엔드·프론트엔드 병렬 → 통합(`go build`·`go vet`) → 내 코드 리뷰 → QA → 전달)과 `TestM4GateBranchParallelRevision`
- 이번 검증과 결과 (Windows 11, 실제 Git, 테스트 provider):
  - 분기 합류: 기획 결과 `legal.needed=false` → 법률 검토 건너뜀(skipped), 합류는 기다리지 않고 진행
  - 회의: 백엔드·프론트엔드 AI가 1라운드에 동의 → 설계 AI가 계약서 작성
  - 병렬 개발: 백엔드·프론트엔드가 서로 다른 worktree·브랜치에서 작업, 백엔드의 `@설계` 질문은 설계 AI가 답함(사람 개입 없음). 통합 worktree에서 두 변경을 병합하고 실제 `go build ./...`·`go vet ./...` 통과, 변경 목록에 go.mod·api/score.go·web/page.go
  - 수정 회차: 리뷰에서 백엔드만 수정 요청 → 백엔드 1회차는 이전 커밋에서 이어서 작업, 수정 의견이 지침에 포함, 프론트엔드는 다시 실행하지 않음, 통합 1회차가 새 백엔드 커밋 포함 → 재리뷰 통과 → 실행 완료
  - 기록: 검토 요청 2건(원래·재리뷰), 반려 결정 1건, 전달 메모, 서비스 저장소 HEAD 불변, 실행 종료 후 worktree 정리
  - `wails build`(Windows amd64) 성공 — `agent-office.exe` 37MB, 58초. 한글·공백 데이터 폴더로 실행 시 DB 생성·스키마 4 적용 확인
  - `go test -count=1 ./...` 전체 통과, 프론트엔드 40건·typecheck·build 통과
- 미검증·알려진 제한: 실제 Codex·Claude로 이 흐름을 돌리지 않음(사용자 승인 필요, 이 Windows PC의 실제 공급자 연결도 미확인). 실제 앱 화면은 실행만 확인(이 환경에 브라우저 조작 도구가 없어 화면 조작 시험은 하지 못함). 이번 브랜치는 아직 push 전이라 3 OS CI 미실행
- 마지막 관련 코드/테스트: `internal/engine/gate_test.go`, `tests/fixtures/workflows/m4-gate.json`
- 다음에 실행할 구체적인 작업: M4 게이트 보고 후 사용자 확인(실제 AI 게이트 실행 여부, push·CI) → M5 사무실·템플릿

- 현재 단계: M4 게이트 (실제 AI, 사용자 요청으로 재실행)
- 구현 완료: 실제 공급자 게이트 시험 `TestRealM4Gate`(기본 비활성). 서비스 저장소는 실제 Go 모듈(go.mod 커밋), 기획·설계·프론트엔드·통합·전달=Claude(Agent SDK, 이 PC의 claude.ai 로그인), 백엔드·QA=Codex(codex-cli 0.161.0, ChatGPT 로그인). 사람 결정(승인·리뷰·도구 사용 허가)은 자동화하지 않고 대기 파일 → 결정 파일로 처리
- 이번 검증과 결과 (Windows 11, 2026-10-08, 1476초 = 약 25분):
  - 공급자 연결: Codex 1턴 시험 통과(Windows `codex.cmd`). Claude 1턴도 호출 성공 — 다만 시험 종료 직후 임시 폴더 삭제가 "다른 프로세스가 사용 중"으로 실패(bridge 종료를 2초 유예로 비동기 처리하는 동안 정리가 먼저 실행된 것, 남은 프로세스는 없었음)
  - 분기 합류: 기획 AI가 `legal.needed=false` 판단 → 법률 검토 skipped, 합류 통과
  - 회의: 백엔드·프론트엔드 AI가 기획서와 설계 지시의 함수 서명 충돌을 지적·동의 → 설계 AI가 차이를 표로 정리한 API 계약 작성(파일 담당·건드리지 말 범위 포함)
  - 병렬 개발: Codex(백엔드 api/)와 Claude(프론트엔드 web/)가 각자 worktree에서 동시 작업·각자 `go test` 통과 → 통합(Claude)이 충돌 없이 병합, cmd/game 추가, 실제 `go build`·`go vet`·`go test ./...` 통과
  - 수정 회차: 리뷰(사람 역할, 직접 diff 검토)에서 `int` 넘침 방지를 백엔드에 요청 → 백엔드 g2가 이전 커밋에서 이어 상한 처리·경계 테스트 추가, 프론트엔드 재실행 없음, 통합 g2는 이전 통합 커밋에서 이어 새 백엔드 커밋 병합·검증 통과 → 재리뷰 통과 → QA(Codex) 검증 통과 보고(리뷰 요청 반영까지 대조) → 전달
  - 기록: 전달 메모 14·검토 요청 2·반려 결정 1·회의 의견 2. 서비스 저장소 HEAD·작업 트리 불변, 브랜치 5개 유지. 엔진을 다시 띄우자 worktree 11개(코드 5·확인용 6) 모두 정리
  - 도구 사용 허가 14건을 사람이 처리: Claude의 PowerShell·Bash 명령, Codex는 Windows 샌드박스에서 Go 임시 폴더를 만들 수 없어 `go test`·`go build`마다 허가 요청
- 미검증·알려진 제한: AI 간 질문(`@담당자ID`)은 실제 AI가 쓰지 않아 실제로는 미확인. Windows에서 Codex의 검증용 명령이 매번 허가를 요구해 사람 부담이 큼(작업 공간 밖 Go 캐시·임시 폴더 쓰기 허용 정책 검토 필요). 시험 종료 직후 엔진이 멈추면 worktree 정리는 다음 실행 때 됨
- 마지막 관련 코드/테스트: `internal/engine/real_gate_test.go`
- 다음에 실행할 구체적인 작업: M4 게이트 보고 후 사용자 확인 → push·3 OS CI → M5 사무실·템플릿

### 2026-10-13 (M5)
- 현재 단계: M5 / 사무실 (브랜치 `feat/m5-office`, `feat/m4-collab` 위). M4 브랜치 CI(run 37754637640) 3 OS 통과 확인, 사용자가 M5 진행 지시
- 구현 완료: 서비스 화면 첫 탭 '사무실'. 담당자마다 책상과 도트 캐릭터(AI·사람 배지), 실제 업무 상태 매핑 — 작업 중(모니터·진행 막대), 회의(회의실 자리로 이동, `StepView.participants` 추가), 사람 대기(주황 카드: 사람 업무·승인·도구 허가·질문·예산), 결과 확인 중(체크리스트), 완료(2초 기쁨 동작·책상 위 문서), 실패·중단(빨간 표시 + 상세의 '다시 시도'). 담당자 클릭·Enter → 오른쪽 상세(연결·업무·실행 보기·내 할 일·결과 열기). 애니메이션은 화면에 보일 때만(탭 전환·창 숨김·화면 밖이면 정지). 이벤트 반영: 일반 이벤트는 100ms 묶음, 완료·실패·승인·질문은 즉시(`urgentEvent`)
- 이번 검증과 결과: `office/model.test.ts`·`scene.test.ts`·`views/Office.test.tsx`·`live.test.tsx` 추가, Go `TestMeetingRunsRoundsThenAIDecides`에 참여자 확인. 전체 Go 테스트·프론트 typecheck·테스트·build 통과
- 미검증·알려진 제한: 실제 앱 화면 확인은 브라우저 조작 도구가 응답하지 않아 게이트에서 진행. 회의 탁자는 1개(동시에 여러 회의면 나머지는 글로 표시)
- 다음에 실행할 구체적인 작업: 접근성(모션 줄이기·키보드·목록 대체, T22)

- 현재 단계: M5 / 접근성
- 구현 완료: 사무실 키보드(화살표·Home·End·Enter·Space)와 선택 담당자 상태 문장(aria-live), 사무실/목록 전환(선택 기억, 좁은 창은 자동 목록), 목록 행마다 같은 상세·동작. '모션 줄이기' 설정을 문서 전체에 적용(`data-reduced-motion`, OS 설정과 같은 CSS), 사무실은 설정을 불러오기 전에도 움직이지 않음. 흐름 편집기에 끌기 대신 쓰는 '선행 업무 추가' 선택(순환이 생기는 후보 제외). 상세 패널 열림 시 초점 이동·Esc 닫기
- 이번 검증과 결과: 설정 불러오기 전 짧게 애니메이션이 시작되는 결함을 테스트로 발견·수정. 프론트 테스트 58건·typecheck 통과
- 다음에 실행할 구체적인 작업: 초기 템플릿 5종

- 현재 단계: M5 / 템플릿
- 구현 완료: `internal/templates`에 게임 출시(기획·시장·법률 쟁점·비용 병렬 → 방향 승인 → 개발·마케팅 → 통합·QA 리뷰 → 출시 승인 → 배포 패키지), 법률 검토(범위·사실 → 근거 조사 → 의견 초안 → 별도 검토 → 사람 결정 → 문서 전달), 부동산 분석(대상·목적 → 자료·품질 점검 → 시장·비용·쟁점 병렬 → 비교·검토 → 보고서) 추가. 서비스 개발·빈 흐름 포함 5종. 담당자는 비워 두고 사용자가 고름. 시장·법률·비용 업무 지침에 '실제 자료 연결이 없으면 수치·근거를 지어내지 않는다', 법률·재무 판단은 사람의 승인·리뷰로
- 이번 검증과 결과: `TestTemplatesAreValidFlows`(5종 구조 검증, 담당자 없음만 남음), `TestDomainTemplatesKeepPeopleInCharge`, `TestTemplatesRunEndToEnd`(4종을 AI 작업·사람 리뷰·승인으로 끝까지 실행) 통과
- 다음에 실행할 구체적인 작업: 키 제외 내보내기 (T20)

- 현재 단계: M5 / 내보내기
- 구현 완료: `internal/export` — 서비스 하나를 ZIP으로(data/*.json: 서비스·조직·사용 역할(상위 포함)·담당자·흐름·버전·실행·시도·결과·메시지·승인·이벤트·작업 공간·설계 요청, files/: 결과 파일, manifest.json·README.txt). 제외: 키 값·키 참조·연결 실행 파일 경로·설정, 로그인 파일, 공급자 세션 ID, 앱 설정. 저장된 키 값과 키 형태 문자열(sk-ant-·sk-·ghp_ 등)은 '[삭제된 비밀값]'으로 가림. 결과 파일은 데이터 폴더 안에서만 읽음. 바인딩 `ExportProject`(저장 대화상자, 임시 파일 후 이름 바꾸기), 개요 탭과 설정 화면의 '내보내기 (키 제외)'
- 이번 검증과 결과: Go 전체·프론트 60건·typecheck 통과
- 다음에 실행할 구체적인 작업: M5 게이트 — 실제 앱에서 사무실 상태 일치, 템플릿 편집·실행, 내보내기 확인

### 2026-10-14 (M5 게이트)
- 현재 단계: M5 게이트 (실제 앱 `wails dev` + 브라우저 조작, 테스트 provider `auto-slow` = AI 업무 하나 20초)
- 이번 검증과 결과:
  - 사무실 상태 일치(서비스 개발 흐름, 담당자 6명): 기획 '작업 중'(모니터 켜짐·진행 막대) → 완료(별·책상 위 문서) + '나' 주황 카드(기획 승인 대기) → 승인 후 설계 회의 때 설계·백엔드·프론트엔드가 회의실 탁자로 이동('회의 중 · 구조·API 계약', 빈 책상엔 의자만) → 백엔드·프론트엔드 동시 '작업 중' → '나' 리뷰 대기 → 백엔드만 수정 요청하자 백엔드만 다시 '작업 중'(프론트엔드는 완료 유지) → 재리뷰 통과 → 실행 완료 후 모두 '대기 중'. 매 단계 상태 문장(aria-live)·목록 보기와 DB 상태가 일치
  - 키보드: 화살표·Home·Enter로 선택과 상세 열기, 상세 열림 시 초점 이동. 목록 보기에서 같은 상세·'내 할 일에서 처리'
  - 템플릿 5종: 화면에서 흐름 생성 → 각 업무 담당자 지정(편집) → 버전 확정 → 실행 → 사람 리뷰·승인 처리 → 법률 검토·게임 출시·부동산 분석·서비스 개발·빈 흐름(업무 추가 후) 실행 모두 succeeded. 세 실행이 동시에 돌 때 사무실이 각 담당자의 실행·업무를 구분해 표시
  - 모션 줄이기: 켜면 사무실 캔버스가 3.8초 동안 한 장면으로 고정(끄면 바뀜), 문서에 `data-reduced-motion` 적용
- 게이트 중 발견·수정한 결함:
  ① 일부 캐릭터 얼굴이 머리색으로 덮임 — 색 선택에 부호 있는 시프트(`>>`)를 써 음수 인덱스 → `>>>`, `looks()` 테스트 추가
  ② 바닥 체크 무늬가 줄무늬로 그려짐(행 계산에 소수) → 수정
  ③ 사무실/목록 선택이 저장되지 않음 — Go 설정 허용 목록에 `ui.officeView` 누락(프론트 테스트는 가짜 API라 못 잡음) → 허용 추가, 프론트가 쓰는 `ui.*` 키를 Go 허용 목록과 대조하는 `TestFrontendSettingKeysAreAllowed`(수정 전 실패 확인)
  ④ 상세 패널 초점 이동이 흐름 편집기의 매 입력마다 일어나 입력칸 초점을 빼앗음(접근성 작업 때 만든 결함) → 열릴 때만 초점 이동하는 `DetailPane`, `ui.test.tsx`(수정 전 실패 확인), 실제 앱에서 이름 입력 중 초점 유지 확인
  ⑤ 선택 테두리가 이름 글자와 겹침 → 칸 높이 조정
- 미검증·알려진 제한: 내보내기의 실제 저장 대화상자는 브라우저 조작으로 다룰 수 없어 바인딩 테스트(`TestExportProjectBinding`)로만 확인. 실제 AI(Codex·Claude)로 사무실을 본 것은 아님(상태 매핑은 공급자와 무관한 실행 기록 기준). Windows·Linux 화면 미시험
- 다음에 실행할 구체적인 작업: M5 게이트 보고 후 사용자 확인 → push·3 OS CI → M6 출시 검증

### 2026-10-14 (M6)
- 현재 단계: M6 / 진단·프로세스 (브랜치 `feat/m6-release`, main 위)
- 구현 완료: `agent-office --self-check [-out 결과.json] [-data-dir 빈 폴더] [-keep]` — 창 없이 설치된 실행 파일로 데이터 폴더·SQLite(역할 저장 → 닫기 → 다시 열기), 키 저장소, 포함된 Claude bridge(`node main.js --probe`: SDK 로드, OS·CPU별 Claude 실행 파일 `--version` 실행, API 호출 없음), Codex·Git 탐지, 테스트 AI로 서비스 개발 흐름(승인·리뷰 포함)·결과 해시 확인, 실행 취소, 앱 재시작 후 기록 복원. 기본은 '에이전트 오피스 진단 *' 임시 폴더(끝나면 삭제), 작업 폴더는 '작업 폴더 (진단)'. 내용이 있는 폴더는 거부(사용자 데이터 보호). Windows GUI 실행 파일은 콘솔이 없어 결과를 파일로도 씀. `internal/proc`: 하위 프로세스 콘솔 창 숨김(Windows `CREATE_NO_WINDOW` — 배포 빌드에서 git·node 호출마다 창이 깜박이는 결함, `go test`·`wails dev`로는 드러나지 않았음), Windows Job Object(kill-on-close, 부모가 먼저 끝난 손자 프로세스도 정리, 실패 시 기존 taskkill로 대체). 공급자·git·연결 확인·검증 명령에 적용. `appVersion`은 릴리스 빌드에서 `-ldflags -X`로 지정
- 이번 검증과 결과: `selfcheck_test.go` 4건(한글 데이터 폴더, 결과 파일·임시 폴더 삭제, 잘못된 폴더, 기존 데이터 폴더 거부), `internal/proc` 손자 프로세스 정리 시험(macOS), bridge `probe.test.ts` 3건. 이 Mac에서 `go run . --self-check` 전 항목 ok(SDK 0.3.288, Claude 2.1.288). 전체 Go·bridge 테스트 통과. 진단의 전체 결과(ok)가 defer에서 계산돼 반환값에 반영되지 않던 결함을 실행으로 발견·수정, 테스트 보강
- 미검증: Windows Job Object·창 숨김은 CI(windows-latest) 결과 전
- 다음에 실행할 구체적인 작업: bridge 동봉 스크립트, macOS dmg·Windows NSIS·Linux deb, 패키지 설치 후 진단을 돌리는 CI

- 현재 단계: M6 / 패키지·측정·안내
- 구현 완료: `scripts/stage-runner.mjs`(bridge dist + 운영용 node_modules, 해당 OS·CPU Claude 실행 파일만), `package-macos.sh`(dmg, 최소 macOS 13 — CGO 플래그로 링커 경고 해소, ad-hoc 서명, `MACOS_SIGN_IDENTITY`·`MACOS_NOTARY_PROFILE` 있으면 서명·공증), `package-windows.sh`(NSIS, bridge 포함·한국어 화면·LZMA, `WINDOWS_SIGN_CERT` 있으면 signtool), `package-linux.sh`(deb, /usr/lib/agent-office, 데스크톱 항목). 번들 ID `com.agent-office.desktop`. `.github/workflows/package.yml`: 4개 패키지 → 한글·공백 경로 설치 → 진단 → 제거 → 성능 측정, 태그 v*는 초안 릴리스. 성능 측정 모드(`--perf-seed`, `AGENT_OFFICE_PERF`, `AGENT_OFFICE_PERF_RUNS=off`)와 `scripts/perf.sh`·`perf.ps1`. `docs/install.ko.md`, README 갱신. 개발자 도구 없는 Mac의 `/usr/bin/git` 대리 실행 파일을 Git 없음으로 처리
- 이번 검증과 결과: CI 4개 패키지 설치·진단 통과(위 run). 성능 결과는 acceptance.md. 측정 중 발견·수정: ① 사무실 캔버스를 프레임마다 다시 할당(유휴 CPU 원인) ② 숨겨진 창에서는 첫 화면 기록이 안 남음(requestAnimationFrame 미호출) ③ macOS에서 다른 앱의 WebKit 프로세스가 측정에 섞이고 종료된 프로세스 때문에 CPU가 음수로 나옴 → 실행 직후 시작된 프로세스만, 양 끝에 살아 있는 프로세스끼리 차이 ④ Chocolatey 503에도 종료 코드 0이라 makensis 없이 진행 → Windows 설치 파일은 Ubuntu(apt nsis)에서 교차 빌드
- 미검증·알려진 제한: 서명·공증(자격증명 없음), Windows·Linux 실제 PC 설치·화면·성능, Linux 실제 X11·Wayland, 설치 패키지에서 실제 AI 공급자 실행, 첫 실행 OS 경고 화면. 목록은 `docs/install.ko.md` '알려진 제한'
- 다음에 실행할 구체적인 작업: M6 게이트 보고 → 사용자 확인(서명 자격증명 여부, Windows PC 시험 여부) → main 병합

### 2026-10-14 (M6 게이트)
- 사용자 확인: 서명·공증 없이 진행, main 병합·push 지시
- 남은 미검증(⚠️): Windows·Linux 실제 PC 설치·화면·성능, Linux 실제 X11·Wayland, 설치 패키지에서 실제 AI 공급자 실행, 첫 실행 OS 경고 화면, 실제 API 키로 모델 API 연결
- 다음에 실행할 구체적인 작업: 출시 태그(`v0.1.0`) 여부 결정, Windows PC에서 설치·`scripts/perf.ps1` 측정

### 2026-10-20 (AI 활동·업무 흐름 수정 UX)

- [x] 재개 가능한 체크박스 계획: `docs/ai-activity-plan.ko.md` — 필수 구현 7항목 완료.
- [x] 공통 AI 활동 패널: 실행 업무·담당자 상세·서비스 현황에서 열기, 서비스/실행/업무/담당자 표시, 대화·결정/실행 로그 구분, 새 기록 이동, 다음 시도 메모, 내 할 일 연결.
- [x] 공개 출력 보존: 기존 실행 이벤트에 1초/16KB 단위 저장, 종료 때 flush, 최종 응답과 보조 세션 기록, 이전 로그 페이지 조회·서비스 범위 검증.
- [x] 흐름 수정: 상단 진입, 전체/선택 업무 범위, 원본 초안 스냅샷, 전후 비교, 캔버스 미리보기·읽기 전용 목록, 이전 제안 추가 수정, 초안 적용·미저장 변경 보호. 스키마 7·Wails 바인딩 반영.
- [x] 검증: 프론트 전체 94개 후 추가한 초점·보조 응답 테스트는 해당 파일에서 통과. 타입 검사·배포 빌드·diff 검사 통과. Go 전체에서 엔진 외 패키지 통과, 엔진은 단독 재실행에서 통과(기존 Windows `true` 실행 파일 부재 테스트 1개 제외).
- [x] 별도 QA 앱에서 현황 진입·대화/로그·메모·비교·미리보기·초안 적용·좁은 창·Escape 초점 복원 확인. DB 읽기로 초안 수정 2·업무 2개·기존 실행 버전 유지 확인. QA 앱 종료.
- 제한: 스크린샷 캡처 시간 초과로 픽셀 단위 검증은 못함. 실제 유료 AI 호출 미실행. 과거 미저장 출력은 복원 불가, 강제 종료 직전 미저장 배치 유실 가능. 상세 증거·후속 참고는 위 계획서에 기록.

### 2026-10-20 (첫 실행 튜토리얼)

- [x] 재개 가능한 계획: `docs/tutorial-plan.ko.md` — 5항목 완료.
- [x] 첫 실행 시 5단계 안내 자동 표시, 완료·건너뛰기·닫기 기록을 기존 앱 설정에 저장. 사이드바 ‘튜토리얼’에서 첫 단계부터 다시 보기. 작성 중인 화면과 입력 유지.
- [x] 이전·다음·완료·Escape, 단계 제목 초점 이동·원래 버튼으로 복원, 반응형·기존 테마 적용. 설정 저장 실패 알림과 늦은 설정 응답 처리, 성능 측정 모드 자동 안내 생략.
- [x] 프론트 전체 102개 테스트, 타입 검사·배포 빌드, Go 설정 허용 목록 검사, 변경 파일 diff 검사 통과.
- 제한: 이번 튜토리얼의 실제 앱 창·다크 모드·키보드 포커스 가두기는 수동 미검증. 자동 테스트는 jsdom 사용. 추가 확인 절차는 위 계획서에 기록.


### 2026-11-04 (AI 요청 기록)

- 계기: 2026-11-03 22:20~22:45 자동 연쇄로 Claude 세션 한도 소진. 앱이 보낸 프롬프트를 저장하지 않아 사후 확인이 어려웠음.
- [x] `ai_calls` 테이블(마이그레이션 0022)과 `providers.Recorded`: 연결 시험을 뺀 모든 공급자 호출의 지시문·프롬프트·준 폴더/결과, 상태·토큰·비용 저장. 기록 실패가 호출을 막지 않음.
- [x] 화면: 서비스 'AI 요청' 탭, '회사에 요청' 화면의 회사 접수 기록. 종류 필터, 이전 기록, 복사.
- 제한: 이전 호출은 기록이 없음. Claude Code·Codex의 기본 지시문과 도구 설명은 앱에서 볼 수 없음. 실제 앱 창에서는 미확인(자동 테스트만).
- 주의: `wails dev`가 켜져 있으면 Go 파일 저장만으로 앱이 다시 빌드·실행되어 실제 DB에 마이그레이션이 적용됨(이번에 21:52 적용).

### 2026-11-09 (프롬프트 수정과 세션 분리)

- [x] 프롬프트 수정: 계획 프롬프트의 "사람이 확인한 뒤 실행" 삭제, 연결 자료 목록 제공, 담당자 간 연락·합의를 지침·완료 조건에 넣지 않게 함. 판단 프롬프트에 다른 부서 업무 표시. 제안에서 만든 업무에 원본 자료 연결(`document_links`, 전에는 0건). 실행 AI의 `ListAgents`·`SendMessage` 차단.
- [x] 판단 묶기: 한 실행의 결과를 한 트랜잭션으로 공유(`AddDocumentVersions`, 이벤트 `batch`), 부서당 판단 1회. 긴 자료는 목차와 앞부분만 전달.
- [x] 단발 호출: Claude의 JSON 호출(판단·계획·협업·접수·보고·배치·조직 정비)은 도구와 Claude Code 기본 지시문 없이 1턴(`ReplyOnly`). 실제 호출 1회로 확인(입력 449토큰). Codex는 기존처럼 파일로 받음.
- [x] 세션 분리: 작업 계획의 `steps`(마이그레이션 0023, 최대 5단계). 단계마다 새 세션이고 앞 단계 결과 중 `uses`에 적은 것만 경로로 받음. 코드 변경이 있으면 한 세션으로 합침. 2KB 넘는 입력·공유 자료는 경로만 전달.
- [x] 세션 상한: Claude 실행 단계 40턴·$3. 넘으면 실패로 끝나고 사유를 표시.
- 미검증: 실제 AI가 계획을 단계로 잘 나누는지, 실제 앱 창의 화면. Codex에는 세션 상한 없음. 상한에 닿은 세션을 자동으로 이어 가지는 않음.
- 다음: 공급자 한도 메시지 감지(리셋까지 새 작업 대기, 실패분 재시도), 판단·계획용 저렴한 모델, 판단·계획까지 포함한 동시 실행 제한.

### 2026-11-09 (마크다운 문서 보기)

- [x] 결과 보기와 공유 자료의 마크다운을 `읽기`/`원문` 탭으로 표시(`react-markdown`, `remark-gfm`). HTML은 실행하지 않고 원격 이미지는 불러오지 않음(`<br>`만 줄바꿈으로 처리). 웹 링크는 기본 브라우저로 열림.
- [x] `새 창에서 보기`: Wails v2는 앱 창이 하나뿐이라, 스크립트·외부 요청을 막은 HTML 사본을 사용자 캐시 폴더에 쓰고 기본 브라우저로 염. 사본은 24시간 뒤 다음 열기 때 삭제.
- 검증: 자동 테스트, Chrome에서 라이트·다크·좁은 폭 화면 확인. 앱 안에서 버튼을 직접 누르는 확인은 미완료.

### 2026-11-09 (목록 나누기)

- [x] 공용 `Paged`: 요청, 실행, 업무, 자료, 판, 받은 사건, 대화·결정, 내 할 일 결정 목록, AI 요청을 페이지로 표시. 새로고침에도 페이지 유지, 필터가 바뀌면 처음으로.
- [x] 요청 탭: 확인 필요·진행 중·끝남으로 나누고, 사람이 볼 일이 없는 카드는 한 줄로 접음. 답변과 완료 보고는 마크다운으로 표시.
- [x] 긴 문서는 정해진 높이 안에서 스크롤.
- 검증: 자동 테스트, 요청 목록은 Chrome에서 실제 스타일로 확인. 다른 화면은 실제 앱 창에서 미확인.
- [x] AI 요청 탭의 프롬프트·지시문도 읽기/원문으로 표시. 요청 탭과 AI 요청 탭은 실행 중인 앱을 실제 데이터로 열어 화면 확인.

### 2026-11-09 (사용 한도 감지와 끝까지 맡기기)

- [x] 한도 감지: 공급자의 사용 한도 메시지를 읽어 그 연결을 리셋 시각까지 멈춤(`provider_holds`, 마이그레이션 0024). 끊긴 단계·AI 작업·접수는 시도 횟수를 쓰지 않고 리셋 후 자동으로 이어짐. 화면 상단에 알림.
- [x] 끝까지 맡기기: 요청마다 켜며 비용 상한 필수. 서비스가 검토 모드여도 등록·계획·실행. 별도 AI가 완료 조건을 검증해 닫거나 재작업(기본 2회). 면제 가능한 도구 위험은 허용하고 AI 질문은 가정으로 진행. 대신 결정한 일을 요청 카드에 기록.
- 멈추는 경우: 면제 불가 위험, 사람 담당, 되돌리기 어려운 조치, 상한·재작업 소진, 실행 실패. 내 할 일로 넘어감.
- 미검증: 실제 AI로 전체 흐름. 한도 문구는 11/3 실제 메시지와 알려진 형식 기준이고 다른 문구는 놓칠 수 있음. 검증 AI는 긴 결과의 목차와 앞부분만 봄.
