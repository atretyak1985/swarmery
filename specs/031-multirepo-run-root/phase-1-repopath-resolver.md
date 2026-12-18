# Phase 1 — Резолвер кореня репо (`internal/repopath`)

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/multirepo-run-root`
**Depends on:** —
**Estimate:** 0.5 дня

---

## Objective

Дати демону одну відповідальну функцію: «за шляхом проєкту й тим, що оголошує план, назви
абсолютний корінь git-репозиторію, у якому запускати прогін — або поясни, чому не можеш».
Пакет не знає ні про БД, ні про worktree, ні про HTTP. Це робить його повністю тестованим на
`t.TempDir()` і не дає логіці резолву розповзтися по двох поверхнях прогону.

---

## Передумова

Перевір перед роботою; якщо не збігається — зупинись і повідом:

```bash
cd /Volumes/Work/swarmery && git rev-parse --abbrev-ref HEAD    # feat/multirepo-run-root
ls tools/swarmery/internal/repopath 2>&1                        # має бути "No such file"
ls tools/swarmery/internal/phasediag/outcome.go                 # існує (зразок чистого пакета)
grep -n "ReclaimEmptyBranch(info.ProjectPath" tools/swarmery/internal/planrun/service.go   # ~243
```

---

## Design

Створити `tools/swarmery/internal/repopath/repopath.go`.

### Публічний контракт

```go
// Package repopath answers ONE question: which git repository root should a run
// execute in? projects.path is the project's ROOT, which for a multi-repo project
// is an umbrella directory holding N checkouts and no .git of its own — handing it
// to git is what made every plan run in such a project die on
// "fatal: not a git repository" before it ever reached the worktree.
package repopath

// ErrNoRepoRoot: no candidate passed validation. Wrapped with the candidates that
// were tried, so the API can say WHAT was checked instead of echoing git's stderr.
var ErrNoRepoRoot = errors.New("no git repository to run in")

// Tokens splits a declared Repo cell into candidate tokens, most specific first.
// Handles every shape the plan format actually produces:
//   "`sk-next` (`/Volumes/Work/ProjectA/sk-next`)" → ["/Volumes/Work/ProjectA/sk-next", "sk-next"]
//   "sk-next (+ helm)"                            → ["sk-next"]
//   "`sk-next` (+ Helm in `sk-k8s-next` / `dk-infrastructure`)"
//                                                 → ["sk-next", "sk-k8s-next", "dk-infrastructure"]
// Pure; unit-tested.
func Tokens(cell string) []string

// Primary is Tokens(cell)[0] as a REPO NAME (never an absolute path), or "" when
// the cell declares nothing. It is the identity planrun compares across phases to
// decide whether a plan spans repos — comparing raw cells would call
// "`sk-next`" and "sk-next (+ helm)" two different repos.
func Primary(cell string) string

// Resolve picks the repo root for a run.
//
// projectPath is projects.path. cells are declared Repo cells in priority order
// (phase doc header, then plan README row, then project.json-derived hints —
// the caller decides the order, this package does not read the DB or config).
//
// A candidate is accepted only when it (a) exists, (b) holds a .git entry, and
// (c) resolves INSIDE projectPath (or equals it). Rejected candidates fall
// through to the next one; projectPath itself is always the last candidate, so a
// single-repo project resolves exactly as it does today even when a doc declares
// a repo that is not on disk.
func Resolve(projectPath string, cells ...string) (string, error)

// FileHints reads a project.json (overlay/project.json or
// <projectPath>/.claude/project.json) and returns its declared repo hints in
// priority order: mainApp first, then repos[] when it holds exactly one entry
// (a longer list names no single run root and is deliberately ignored).
// Missing or unparseable file ⇒ nil, no error: a hint source is advisory.
func FileHints(jsonPath string) []string
```

### Правила реалізації

1. **`Tokens`** — витягти всі бектик-обгорнуті фрагменти регексом `` `([^`]+)` ``. Якщо їх немає,
   узяти текст до першого з `(`, `,`, `/`, `·` і обрізати пробіли. Абсолютні шляхи (`filepath.IsAbs`)
   ставити **першими**, зберігаючи відносний порядок решти. Порожні токени й токени `—`, `-`, `n/a`
   (регістронезалежно) відкидати.
2. **`Resolve`** — для кожного `cell` пройти його `Tokens`; кожен токен перетворити на кандидата:
   абсолютний беремо як є, відносний — `filepath.Join(projectPath, token)`. Наприкінці додати
   `projectPath`. Перший кандидат, що проходить `accept`, і є відповіддю.
3. **`accept(projectPath, cand)`** — послідовно:
   - `filepath.EvalSymlinks` для обох (помилка ⇒ кандидат відхилено);
   - `os.Stat(filepath.Join(real, ".git"))` має існувати — **і тека, і файл** годяться
     (`.git`-файл — це checkout worktree; відмовляти йому було б хибно);
   - containment: `rel, err := filepath.Rel(realProject, realCand)`; приймати лише `rel == "."`
     або `rel`, що не починається з `..` і не абсолютний.
   Порядок обов'язковий: `EvalSymlinks` **до** `Rel`, інакше симлінк усередині проєкту, що
   вказує назовні, пройде строкову перевірку префікса.
4. **Помилка** — `fmt.Errorf("%w: %s is not a git repository and no declared repo resolved (tried: %s)", ErrNoRepoRoot, projectPath, strings.Join(tried, ", "))`.
   `tried` — кандидати у тому порядку, у якому їх перевіряли: це і є текст, який побачить користувач
   замість `fatal: not a git repository`.
5. **Ніяких викликів git.** Наявність `.git` перевіряється файловою системою; запускати `git` тут —
   це і повільно, і повертає нас до тієї самої помилки, яку ми прибираємо.

### Тести (`repopath_test.go`)

Будувати фікстури на `t.TempDir()`: тека `proj/` без `.git`, усередині `proj/sk-next/.git/` (тека)
і `proj/other/.git` (файл — імітація checkout worktree).

Обов'язкові випадки:

- `Tokens` для всіх трьох реальних форм із плану 48 (див. контракт вище) + порожня комірка + `—`.
- `Primary` ніколи не повертає абсолютний шлях: для `` "`sk-next` (`/abs/sk-next`)" `` → `sk-next`.
- Мультирепо: `Resolve(proj, "`sk-next`")` → `proj/sk-next`.
- Одно-репо (регресійний, **найважливіший**): `proj/.git` існує, комірка оголошує `nonexistent-repo`
  → повертається `proj`.
- `.git`-файл приймається так само, як `.git`-тека.
- Втеча за межі: `Resolve(proj, "../outside")` і симлінк `proj/escape → <інший TempDir із .git>`
  обидва відхиляються; результат — `ErrNoRepoRoot`, а не шлях назовні.
- Порядок пріоритету: дві комірки, обидві валідні → виграє перша.
- `FileHints`: файл із `mainApp` + `repos` з 3 елементів → `["sk-next"]`; без `mainApp`, `repos`
  з одного елемента → цей один; відсутній файл → `nil`.
- Текст помилки містить перевірені кандидати (`strings.Contains`).

---

## Agent prompt (copy-paste)

> **Repo:** `/Volumes/Work/swarmery`, гілка `feat/multirepo-run-root` (створити від `dev`, якщо її ще немає).
>
> **Прочитай спершу:**
> - `tools/swarmery/internal/phasediag/outcome.go` — зразок чистого пакета з тестами в цьому кодбейсі.
> - `tools/swarmery/internal/worktree/worktree.go:400-430` — чому «git не зміг відповісти» тут
>   помилка, а не «немає гілки»; наш резолвер має зробити так, щоб цей вхід більше не траплявся.
> - `/Volumes/Work/swarmery-workspace/projecta/workspace/working/2026/07/24/sk-next-map-perf-remediation/plan/README.md`
>   (таблиця «Phase sequencing», колонка `Repo`) і `phase-1-…md:5`, `phase-5-…md:5` — реальні форми
>   комірки, які треба парсити.
>
> **Завдання:**
> 1. Створи пакет `tools/swarmery/internal/repopath` з `Tokens`, `Primary`, `Resolve`, `FileHints`,
>    `ErrNoRepoRoot` — точно за контрактом і правилами з `plan/phase-1-repopath-resolver.md`.
> 2. Напиши `repopath_test.go`, що покриває **всі** перелічені випадки; фікстури — `t.TempDir()`,
>    жодних звернень до реальних шляхів на машині.
> 3. Нічого поза новим пакетом не чіпай: підключення до planrun/phaserun — це фаза 3.
>
> **Перевірка:**
> ```bash
> cd tools/swarmery
> go vet ./internal/repopath/...
> go test ./internal/repopath/... -cover      # покриття ≥ 85 % (пакет чистий, нижче не має бути)
> make test                                    # решта пакетів не зачеплена
> ```
>
> **Звіт:** назви публічний API у фінальному вигляді, відсоток покриття й будь-яку форму комірки
> `Repo`, яку довелося обробити інакше, ніж описано в дизайні.

---

## Acceptance criteria

- [x] Пакет `tools/swarmery/internal/repopath` існує й експортує `Tokens`, `Primary`, `Resolve`, `FileHints`, `ErrNoRepoRoot`.
- [x] `Resolve` повертає під-репо для мультирепо-проєкту й `projectPath` для одно-репо (обидва випадки в тестах).
- [x] Кандидат поза межами `projectPath` (через `..` і через симлінк) відхиляється — тест доводить.
- [x] `.git` як тека і як файл приймаються однаково — тест доводить.
- [x] Помилка `ErrNoRepoRoot` містить перелік перевірених кандидатів.
- [x] `go test ./internal/repopath/... -cover` ≥ 85 %; `make test` зелений.

## Completion Report

Закрито 2026-07-30. Коміт `b71a98d` (+ доповнення в `6c339e7`), змерджено в `dev` як `40cdcae`.

Створено `tools/swarmery/internal/repopath` — чистий пакет без БД, git-підпроцесів і конфігів:

- `Tokens` / `Primary` — розбір комірки `Repo` в усіх формах, які реально є в планах
  (`` `sk-next` (`/abs/sk-next`) ``, `sk-next (+ helm)`, кілька бектик-токенів); абсолютні шляхи
  сортуються першими, `Primary` ніколи не повертає абсолютний шлях (це ідентичність для порівняння
  фаз між собою).
- `Resolve` — кандидат приймається лише якщо існує, має `.git` (тека **або** файл — лінкований
  worktree теж репозиторій) і лежить усередині проєкту; `projectPath` завжди останній кандидат.
- `FileHints` — `mainApp`, далі `repos[]` **лише** якщо в ньому один елемент (список із семи не
  називає єдиного кореня, і вгадувати з нього — не рішення).

**Відхилення від дизайну (одне, свідоме):** `/` прибрано з набору роздільників у безбектиковій
гілці `Tokens`. За початковим правилом `tools/swarmery` перетворилося б на `tools`, а `N/A` — на
`N`; тобто вкладений шлях-репозиторій резолвився б у чужу теку й «виглядав робочим». Тест
`nested path survives` це фіксує.

Безпека: `EvalSymlinks` виконується **до** перевірки вкладеності — комірка приходить із markdown і
є недовіреним входом; тести `RefusesEscapeViaDotDot` і `RefusesEscapeViaSymlink` доводять, що
worktree не можна винести за межі проєкту.

Пізніше в цей же пакет додано `SameDir` та `InheritedSettings` (наслідок перевірки у фазі 4 —
див. `phase-4-verify-end-to-end.md`).

Перевірка: `go test ./internal/repopath/... -cover` → **95.7 %**; `make test` зелений.
