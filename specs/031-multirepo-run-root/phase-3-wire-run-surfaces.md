# Phase 3 — Підключення резолву до planrun/phaserun, вокабуляр помилок і промпт

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/multirepo-run-root`
**Depends on:** 1, 2
**Estimate:** 1 день

---

## Objective

Замінити `info.ProjectPath` як аргумент git-механіки на **резолвлений корінь репо** в обох
поверхнях прогону, віддати користувачеві зрозумілу 409-у замість сирого `fatal:`, і сказати
агентові в промпті, у якому саме репо він опинився.

---

## Передумова

Перевір перед роботою; якщо не збігається — зупинись і повідом:

```bash
cd /Volumes/Work/swarmery && git rev-parse --abbrev-ref HEAD              # feat/multirepo-run-root
ls tools/swarmery/internal/repopath/repopath.go                            # фаза 1 злита
grep -n "repo" tools/swarmery/internal/store/migrations/0046_epic_phase_repo.sql  # фаза 2 злита
grep -n "ProjectPath" tools/swarmery/internal/planrun/service.go           # 163,184,243,250,253,265,423,435,502
grep -n "ProjectPath" tools/swarmery/internal/phaserun/service.go          # 178,202,241,248,259,266,270,297,479,498,568
```

---

## Design

### 1. Спільний хелпер резолву (по одному на пакет, щоб не плодити залежностей)

Обидва сервіси отримують поле:

```go
// RepoRoot resolves the git repository a run executes in from the project path and
// the repos the plan declares. Injected as a seam so tests can resolve without a
// real git checkout; nil ⇒ repopath.Resolve.
RepoRoot func(projectPath string, cells ...string) (string, error)
```

`nil` ⇒ виклик `repopath.Resolve`. Це той самий стиль сіву, що вже вживається для `Git`, `UUID`,
`now`, `Go` (`planrun/service.go:92-108`).

### 2. `planrun` — резолв на рівні плану

- `loadPlan` (`:483-513`): у `SELECT` додати `w.root_path` через
  `LEFT JOIN workspaces w ON w.project_id = p.id`, а в `loadPhases` (`:516…`) — колонку `repo`.
  `planInfo` отримує `WorkspaceRoot string`, `Phase` — `Repo string`.
- Новий метод `runRoot(info planInfo) (string, error)`:
  1. зібрати `cells` з фаз, які ще **не** завершені (`allComplete`-логіка вже є) — у порядку `seq`;
  2. звести їх до множини `repopath.Primary(cell)`, відкинувши порожні;
  3. якщо різних > 1 → `&PlanSpansReposError{Repos: […]}`;
  4. інакше `cells = [оголошена комірка] + FileHints(<WorkspaceRoot>/overlay/project.json) +
     FileHints(<ProjectPath>/.claude/project.json)` і викликати `s.repoRoot(info.ProjectPath, cells...)`.
- У `Start` викликати `runRoot` **одразу після** гейта `info.ProjectPath == ""` (`:184`) — до
  взяття single-flight слоту, бо це чисте admission-рішення. Далі всі п'ять місць
  (`:243`, `:250`, `:253`, `:265`, плюс `:435` у `DeleteRunBranch`) отримують `root` замість
  `info.ProjectPath`.
- `DeleteRunBranch` (`:423-435`) резолвить так само: видаляти гілку треба в тому ж репо, де її
  створили, інакше кнопка «видалити гілку» тихо не робить нічого.

Нові сентинели поруч із наявними (`:36-60`):

```go
// ErrNoRepoRoot: neither the project path nor anything the plan declares is a git
// repository (409). Wraps repopath.ErrNoRepoRoot so errors.Is matches either way.
ErrNoRepoRoot = errors.New("no git repository to run in")

// ErrPlanSpansRepos: the plan's unfinished phases declare more than one repo, and a
// plan run executes in ONE worktree (409). Returned as *PlanSpansReposError.
ErrPlanSpansRepos = errors.New("plan spans multiple repositories")
```

`PlanSpansReposError{Repos []string}` з `Error()`, що перелічує репо, і `Is(target) bool` —
за зразком `BranchDirtyError` (`:62-79`).

### 3. `phaserun` — резолв на рівні фази

- `loadPhase` (`:546-574`): додати `e.repo` і `w.root_path` (той самий `LEFT JOIN workspaces`).
- `runRoot(info phaseInfo)`: `cells = [info.Repo] + FileHints(overlay) + FileHints(.claude)` →
  `repopath.Resolve`. Перевірки «план охоплює кілька репо» тут немає: фаза — одна.
- Замінити `info.ProjectPath` у `:241`, `:248`, `:259`, `:266`, `:270`, `:297`, `:498`.
  **Особливо `:259`** (`ReclaimEmptyBranch(info.ProjectPath, prev)` для попередньої гілки) —
  вона теж має вимірюватися в резолвленому репо.

### 4. Вокабуляр помилок API

`internal/api/runconflict.go:27-61` — додати два стабільні коди:

```go
// The project path is not a git repository and nothing the plan declares resolved
// to one. Distinct from codeNoProjectPath ("we have no path at all"): here we have
// a path, it is simply not a checkout — the fix is a `Repo` cell or project.json.
codeNoRepoRoot = "no-repo-root"
// A plan run executes in ONE worktree; its unfinished phases name several repos.
codePlanSpansRepos = "plan-spans-repos"
```

Мапінг:
- `internal/api/planrun.go` (switch на `:93-135`): дві нові гілки **вище** `case err != nil`;
  для `PlanSpansReposError` — `writeConflictFields(w, codePlanSpansRepos, err.Error(),
  map[string]any{"repos": e.Repos})`.
- `internal/api/phaserun.go:120` — гілка для `ErrNoRepoRoot`.
- Текст помилки `ErrNoRepoRoot` іде з `repopath` і вже містить перевірені кандидати; не
  переписувати його на загальний — саме конкретика і є цінністю (порівняй із тим, що бачив
  користувач: `fatal: not a git repository … Stopping at filesystem boundary`).

### 5. Промпт: сказати агентові, де він

`planrun/prompt.go:118-146` і `phaserun/prompt.go:35-43` — додати в шаблон рядок, який рендериться
**тільки** коли резолвлений корінь ≠ `projects.path`:

```
Your working directory is the repository `{{.RepoName}}` at `{{.RepoRoot}}` — a checkout INSIDE
the project root `{{.ProjectPath}}`. Paths in this plan may be written from the project root
(e.g. `{{.RepoName}}/src/...`); inside your worktree that same file is `src/...`. Do not create a
`{{.RepoName}}/` directory to make a path match.
```

Це не косметика: плани мультирепо-проєктів посилаються на `sk-next/src/components/...`, і без
цього рядка агент створить `sk-next/sk-next/src`.

### 6. Тести

`planrun/service_test.go`, `phaserun/service_test.go` (обидва вже мають fake-worktree та
fake-git — використати їх, нових каркасів не будувати):

- Мультирепо: `projects.path` = тека без `.git`, усередині — репо; фази оголошують його →
  `Start` доходить до `Acquire`, і **аргумент `repoRoot`, який отримав fake-worktree, дорівнює
  під-репо**, а не `projects.path` (перевіряти саме записаний аргумент — інакше тест не доводить нічого).
- Регресія одно-репо: `projects.path` сам є репо, фази не оголошують нічого → аргумент незмінний.
- `ErrNoRepoRoot`: нічого не резолвиться → `Start` повертає сентинел і **не** створює worktree,
  не пише `plan_runs`, звільняє single-flight слот (повторний `Start` не дає `ErrRunning`).
- `ErrPlanSpansRepos`: незавершені фази оголошують `sk-next` і `sk-controlbox` → сентинел зі
  списком; **завершені** фази з іншим репо не рахуються (граничний випадок, легко зіпсувати).
- `DeleteRunBranch` резолвить той самий корінь, що й `Start`.
- API-тести (`api/planrun_test.go`, `api/phaserun_test.go`): 409 з `code:"no-repo-root"` і
  `code:"plan-spans-repos"` (+ поле `repos`).
- Промпт: рендер містить рядок про репо лише коли корінь ≠ шлях проєкту.

---

## Agent prompt (copy-paste)

> **Repo:** `/Volumes/Work/swarmery`, гілка `feat/multirepo-run-root` (фази 1 і 2 вже в ній).
>
> **Прочитай спершу:**
> - `tools/swarmery/internal/repopath/repopath.go` — контракт `Resolve`/`Primary`/`FileHints`.
> - `tools/swarmery/internal/planrun/service.go` цілком; `internal/phaserun/service.go` цілком.
> - `tools/swarmery/internal/api/runconflict.go` — правила вокабуляру кодів (вони частина
>   контракту API, формулювання не міняти довільно).
> - `tools/swarmery/internal/api/planrun.go:60-140` — порядок гілок у switch: нові гілки лише
>   ВИЩЕ `case err != nil`, інакше вони мертві.
>
> **Завдання** — рівно за `plan/phase-3-wire-run-surfaces.md`, розділи 1–6.
>
> **Інваріанти, які не можна порушити:**
> - Проєкт, чий `projects.path` уже є git-репо, мусить резолвитися в нього — навіть якщо док
>   оголошує репо, якого немає на диску. Це перевіряється тестом, не оком.
> - Резолв робиться ДО взяття single-flight слоту; будь-яка помилка admission не залишає ні
>   worktree, ні рядка в `plan_runs`, ні зайнятого слоту.
> - Усі місця, що передавали `info.ProjectPath` у `Wt.*`, переходять на резолвлений корінь —
>   перевір `grep -n "ProjectPath" `: після правки жоден виклик `s.Wt.` не має його приймати.
>
> **Перевірка:**
> ```bash
> cd tools/swarmery
> grep -n "s.Wt\..*ProjectPath" internal/planrun/service.go internal/phaserun/service.go   # порожньо
> go test ./internal/planrun/... ./internal/phaserun/... ./internal/api/... -cover
> make test && make build
> ```
>
> **Звіт:** список змінених місць передачі кореня, покриття трьох пакетів, і текст 409-ої, яку
> тепер поверне задача 48 у разі невдалого резолву (дослівно).

---

## Acceptance criteria

- [x] Жоден виклик `s.Wt.*` у `planrun`/`phaserun` не приймає `info.ProjectPath` (доводиться `grep`).
- [x] Мультирепо-тест доводить, що fake-worktree отримав під-репо як `repoRoot`.
- [x] Регресійний одно-репо тест доводить незмінний аргумент.
- [x] `ErrNoRepoRoot` і `ErrPlanSpansRepos` існують, повертаються з `Start`, не залишають слоту/worktree/рядка в `plan_runs`.
- [x] API віддає 409 з `code:"no-repo-root"` і `code:"plan-spans-repos"` (з полем `repos`) — тести є.
- [x] Завершені фази не впливають на перевірку «план охоплює кілька репо» (тест).
- [x] `DeleteRunBranch` в обох сервісах працює в резолвленому репо (тест).
- [x] Промпт містить блок про корінь репо лише коли він відрізняється від шляху проєкту (тест).
- [x] `make test` зелений; покриття `planrun`/`phaserun`/`api` не нижче, ніж до змін.

## Completion Report

Закрито 2026-07-30. Коміт `b71a98d` (+ `6c339e7`), змерджено в `dev` як `40cdcae`.

- Обидва сервіси отримали сів `RepoRoot func(projectPath string, cells ...string) (string, error)`
  (`nil` ⇒ `repopath.Resolve`) і метод `runRoot`. Резолв відбувається **після** читання доку і
  **до** взяття single-flight слоту: помилка резолву — це вердикт admission, який не має лишати ні
  worktree, ні рядка в `plan_runs`, ні зайнятого слоту (тест доводить усі три).
- `loadPlan`/`loadPhase` дотягують `epic_phases.repo` і `workspaces.root_path` через
  `LEFT JOIN workspaces` (join дорадчий — проєкт без змапленого воркспейсу мусить вантажитись).
- Усі виклики `s.Wt.*` в обох пакетах і обидва `DeleteRunBranch` перейшли на резолвлений корінь;
  `grep -n "s.Wt\..*ProjectPath"` порожній.
- `ErrNoRepoRoot` (аліас `repopath.ErrNoRepoRoot` — щоб `errors.Is` матчився крізь обгортку) і
  `PlanSpansReposError` зі списком репо. **Завершені** фази у визначення «план охоплює кілька репо»
  не входять: план, чия зроблена фаза жила в інфра-репо, сьогодні репо не розділяє, і відмова
  зам'янула б решту роботи за конфліктом, якого вже немає.
- API: коди `no-repo-root` і `plan-spans-repos` (з полем `repos`) в обох поверхнях; текст помилки
  з `repopath` передається дослівно — саме перелік перевірених кандидатів і є цінністю проти
  колишнього `fatal: not a git repository`.
- `BuildPromptIn` в обох пакетах: блок орієнтації рендериться **лише** коли корінь ≠ шлях проєкту.
  Без нього агент «лагодить» шлях `sk-next/src/...` створенням вкладеної теки `sk-next/`.

**Відхилення:** наявні тести обох сервісів працюють на фікстурних шляхах, яких немає на диску, тож
їм проставлено тотожний резолвер (`RepoRoot = func(p, …) { return p, nil }`), а нові тести резолву
навпаки вимикають сів (`RepoRoot = nil`) і перевіряють **аргумент**, який отримав fake-worktree, —
інакше тест не доводив би, куди насправді пішов прогін.

Пізніше в ту саму пару сервісів додано `RunSpec.SettingsFile` (наслідок фази 4).

Перевірка: `go test ./internal/planrun/... ./internal/phaserun/... ./internal/api/...` зелений;
покриття **76.3 % / 88.8 %** і без падіння в `api`.
