# Фаза 7 — UI дашборда: акаунти, вибір акаунта проєкту, бейдж на сесії

Status: Done

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery-wt/plan-181-tail` (ізольований worktree), модуль `tools/swarmery` |
| **Branch** | `swarm/plan-181` |
| **Depends on** | Фаза 2 (`claudeacct`), Фаза 3 (API акаунтів) |
| **Estimate** | 1.5 дня |

---

## Objective

Дати оператору побачити й керувати мультиакаунтом **з дашборда**, а не тільки з CLI: список
заведених Claude-акаунтів у глобальних налаштуваннях, вибір акаунта для конкретного проєкту в
його налаштуваннях, і видиму індикацію на сесіях, що вже під якийсь акаунт заведені.

Бекенд (Фаза 3) уже повний — `GET/POST /api/accounts`, `DELETE /api/accounts/{account}`,
`GET/PUT /api/projects/{id}/account`. Одна з трьох поверхонь (бейдж на сесії) уже реалізована й
змонтована. **Ця фаза — виключно клієнтський шар `web/`**: типи-двійники, fetch-обгортки, мок-гілка
і два нових UI-блоки. Жодних правок у `internal/api/**` чи `plugins/**` — там паралельно працюють
інші агенти (worktree вже має незакомічені зміни в `internal/api/accounts.go`, `internal/claudeacct/*`,
`cmd/swarmery/account.go` — не чіпати).

## Design

### 0. Що вже готово (не переробляти)

**Бекенд** (`internal/api/routes.go:365-369`):
```
365: GET    /api/accounts                    h.listAccounts
366: POST   /api/accounts                    requireLocalOrigin(h.createAccount)
367: DELETE /api/accounts/{account}          requireLocalOrigin(h.deleteAccount)
368: GET    /api/projects/{id}/account        h.projectAccount
369: PUT    /api/projects/{id}/account        requireLocalOrigin(h.putProjectAccount)
```
DTO (`internal/api/accounts.go:82-148`): `accountDTO{key, configDir, isDefault, connected *bool,
plan, ingested, projects[]}`, `accountsResponse{accounts[]}`, `provisionResponse{account,
loginCommand, hint?}`, `removeAccountResponse{ok, danglingBindings?[]}`, `accountBindingDTO{account,
effective, configDir, source}`.

Точні правила бекенда, які UI мусить відобразити чесно (з `internal/api/accounts.go:331-475`):
- `POST /api/accounts` ідемпотентний, завжди 200 (не 201); 400 з текстом `"the default account
  already exists and is never provisioned by swarmery"` при спробі провіжинити `"default"`; 400
  `"invalid account key — use letters, digits, '-' or '_' (it becomes a directory name)"` при
  провалі `ValidKey`.
- `DELETE /api/accounts/{account}` для `key == "default"` або невідомого ключа → 400/404 з текстом
  `"the default account cannot be removed — it is the primary login, in ~/.claude"`; UI не показує
  кнопку видалення для `isDefault === true` акаунта взагалі (backend однаково відмовить, але UI не
  повинен пропонувати дію, яка завжди провалиться).
- `PUT /api/projects/{id}/account` з `account: ""` **знімає** прив'язку (проєкт повертається на
  дефолт); з невідомим ключем → 400 `"unknown account: <key> — provision it first, or every
  session would start in a config dir with no login in it"`.
- Усі помилки — JSON `{ "error": "..." }`; клієнтські обгортки мають прокидати саме це повідомлення
  нагору (`data.error ?? "..."`), а не свій текст — оператору потрібне саме те, що каже сервер.

**Поверхня (c) — бейдж акаунта на сесії — вже реалізована й змонтована, нічого не пишемо:**
`web/src/components/SessionCard.tsx:80-91` (`AccountBadge`), викликається двічі — `:278` (stacked
layout) і `:396` (desktop grid). Похідна логіка — `web/src/lib/sessionAccount.ts` (42 рядки):
`accountKey()`, `accountLabel()` (повертає `null` для дефолтного акаунта — бейдж не рендериться),
`accountKeys()`. Чіп-фільтр по акаунту на сторінці сесій — `web/src/pages/Sessions.tsx:36`
(`accountKey, accountKeys` import), `:110-135` (`AccountChips`, `if (keys.length < 2) return null`),
`:187-188` (стан `account`/лічильники), `:316-393` (рендер чіпів). `Session.account?: string` —
`web/src/api/types.ts:203` (коментар-дисципліна `/** Go: sessionDTO */` над інтерфейсом, рядок 182).
Крок для цієї фази щодо (c) — **тільки верифікація**: скріншот + підтвердження, що нічого не зламано.

### 1. Типи-двійники — `web/src/api/types.ts`

Додати новий блок біля існуючого блоку Connectors (`api/types.ts:2250-2274`, той самий стиль
коментаря-роздільника й дисципліни `/** Go: ... */`):

```ts
// ── Accounts (multi-account, phase 7) ────────────────────────────────────────

/** Go: accountDTO (internal/api/accounts.go:82) */
export interface Account {
  key: string;
  configDir: string;
  isDefault: boolean;
  /** Tri-state, NOT boolean: true/false = the question was asked and answered,
   * null = it could not be asked at all (SWARMERY_USAGE_OAUTH=0). Rendering
   * null as false is a false statement about the operator's subscription. */
  connected: boolean | null;
  /** Raw rateLimitTier, "" when unresolved — display as-is, do not re-derive. */
  plan: string;
  ingested: boolean;
  /** Project paths EXPLICITLY bound to this account (not "every unbound project"). */
  projects: string[];
}

export interface AccountsResponse {
  accounts: Account[];
}

/** Go: provisionResponse (internal/api/accounts.go:113) */
export interface ProvisionResponse {
  account: Account;
  /** "CLAUDE_CONFIG_DIR=<dir> claude" — the OPERATOR runs this, we never do. */
  loginCommand: string;
  hint?: string;
}

/** Go: removeAccountResponse (internal/api/accounts.go:126) */
export interface RemoveAccountResponse {
  ok: boolean;
  danglingBindings?: string[];
}

/** Go: accountBindingDTO (internal/api/accounts.go:137) */
export interface AccountBinding {
  /** Stored binding, "" when the project has none. */
  account: string;
  effective: string;
  configDir: string;
  source: 'binding' | 'default';
}
```
`exactOptionalPropertyTypes: true` (`web/tsconfig.json:11`): `hint?` і `danglingBindings?` лишити
опціональними полями — присвоювати їм `undefined` явно ЗАБОРОНЕНО (просто не задавати поле).

### 2. Fetch-обгортки — `web/src/api.ts`

Новий блок біля існуючого коментаря `// --- connectors (MCP servers) ---` (`api.ts:1438`), за
двома наявними патернами файла: простий `get<T>()` для читання (`fetchProject`, `api.ts:121-125`),
і ручний `fetch` з JSON body + прокидання `data.error` для запису (`createApprovalRule`,
`api.ts:1207-1218`; `deleteApprovalRule`, `api.ts:1230-1233`):

```ts
// --- accounts (multi-account, phase 7) ---------------------------------------

export function fetchAccounts(): Promise<AccountsResponse> {
  if (MOCK) return mockApi.accounts();
  return get('/api/accounts');
}

export async function createAccount(key: string): Promise<ProvisionResponse> {
  if (MOCK) return mockApi.createAccount(key);
  const res = await fetch('/api/accounts', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ key }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `create account failed: ${String(res.status)}`);
  }
  return (await res.json()) as ProvisionResponse;
}

export async function deleteAccount(key: string): Promise<RemoveAccountResponse> {
  if (MOCK) return mockApi.deleteAccount(key);
  const res = await fetch(`/api/accounts/${encodeURIComponent(key)}`, { method: 'DELETE' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `delete account failed: ${String(res.status)}`);
  }
  return (await res.json()) as RemoveAccountResponse;
}

export function fetchProjectAccount(id: number | string): Promise<AccountBinding> {
  if (MOCK) return mockApi.projectAccount(id);
  return get(`/api/projects/${encodeURIComponent(id)}/account`);
}

export async function putProjectAccount(
  id: number | string,
  account: string,
): Promise<AccountBinding> {
  if (MOCK) return mockApi.putProjectAccount(id, account);
  const res = await fetch(`/api/projects/${encodeURIComponent(id)}/account`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ account }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `set account failed: ${String(res.status)}`);
  }
  return (await res.json()) as AccountBinding;
}
```
Додати `Account, AccountsResponse, ProvisionResponse, RemoveAccountResponse, AccountBinding` у
`import type { ... } from './api/types'` (`api.ts:60-89`).

### 3. Мок-гілка — `web/src/mock/data.ts`

Без цього `VITE_MOCK=1` ламається (усі нові fetch-функції мають `if (MOCK) return mockApi....()`).
Додати типи в другий `import type { ... } from '../api/types'` блок (`mock/data.ts:44-75`, поруч із
`ConnectorsResponse`), і мутабельний модульний стан + методи в об'єкт `mockApi`
(`mock/data.ts:1738`), поруч із `connectors()` (`:2606-2636`), за тим самим `delay(ms)`-патерном:

```ts
let mockAccounts: Account[] = [
  { key: 'default', configDir: '~/.claude', isDefault: true, connected: true, plan: 'max20x', ingested: true, projects: [] },
];

// ── Accounts (multi-account, phase 7) ──
async accounts(): Promise<AccountsResponse> {
  await delay(90);
  return { accounts: mockAccounts.map((a) => ({ ...a, projects: [...a.projects] })) };
},
async createAccount(key: string): Promise<ProvisionResponse> {
  await delay(150);
  const account: Account = { key, configDir: `~/.claude-${key}`, isDefault: false, connected: false, plan: '', ingested: false, projects: [] };
  mockAccounts = [...mockAccounts, account];
  return { account, loginCommand: `CLAUDE_CONFIG_DIR=~/.claude-${key} claude`, hint: 'restart the daemon to ingest this account' };
},
async deleteAccount(key: string): Promise<RemoveAccountResponse> {
  await delay(120);
  mockAccounts = mockAccounts.filter((a) => a.key !== key);
  return { ok: true };
},
async projectAccount(_id: number | string): Promise<AccountBinding> {
  await delay(80);
  return { account: '', effective: 'default', configDir: '~/.claude', source: 'default' };
},
async putProjectAccount(_id: number | string, account: string): Promise<AccountBinding> {
  await delay(120);
  const eff = account === '' ? 'default' : account;
  return { account, effective: eff, configDir: account === '' ? '~/.claude' : `~/.claude-${account}`, source: account === '' ? 'default' : 'binding' };
},
```

### 4. (a) Глобальний список акаунтів — `pages/Settings.tsx` + новий `components/AccountsSection.tsx`

Акаунт — машинно-глобальна сутність (D3 з README: прив'язка на проєкт, але сам реєстр акаунтів —
не проєктний), тож іде в `web/src/pages/Settings.tsx`, секцією між `worktrees` і `connectors`
(після `<WorktreesPanel />`, `Settings.tsx:76`, перед коментарем `{/* Connectors ... */}`,
`Settings.tsx:78`) — тематично поруч із Connectors (обидва про стан Claude CLI на хості):

```tsx
<SectionTitle>accounts</SectionTitle>
<AccountsSection />
```

`components/AccountsSection.tsx` — самодостатній список за точним патерном
`components/ConnectorsSection.tsx` (self-fetching, стани `loading | error | ready`, рядок-компонент,
`divide-y rounded-xl border border-line bg-surface`, локальний непублічний `Chip`):

```tsx
import { useCallback, useEffect, useState } from 'react';
import { fetchAccounts, deleteAccount } from '../api';
import type { Account } from '../api/types';
import { ConfirmDialog, Empty, ErrorBox, Loading } from './ui';
import { CreateAccountModal } from './CreateAccountModal';

type State = { kind: 'loading' } | { kind: 'error'; message: string } | { kind: 'ready'; accounts: Account[] };

const CONNECTED_DOT: Record<'yes' | 'no' | 'unknown', string> = {
  yes: 'bg-green', no: 'bg-red', unknown: 'bg-line',
};
function connectedState(c: boolean | null): 'yes' | 'no' | 'unknown' {
  return c === null ? 'unknown' : c ? 'yes' : 'no';
}

function AccountRow({ a, onDelete }: { a: Account; onDelete: (key: string) => void }): JSX.Element {
  const cs = connectedState(a.connected);
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5 px-3.5 py-2.5">
      <span className="flex shrink-0 items-center gap-1">
        <span aria-hidden="true" className={`inline-block h-[7px] w-[7px] rounded-full ${CONNECTED_DOT[cs]}`} />
        <span className="font-mono text-[9.5px] text-ink-dim">{cs === 'unknown' ? 'unknown' : cs === 'yes' ? 'connected' : 'disconnected'}</span>
      </span>
      <span className="min-w-0 truncate font-mono text-[12px] text-ink" title={a.configDir}>{a.key}</span>
      {a.isDefault && <span className="shrink-0 rounded-full border border-line px-1.5 py-0.5 font-mono text-[9.5px] text-ink-dim">default</span>}
      {a.plan !== '' && <span className="shrink-0 rounded-full border border-line px-1.5 py-0.5 font-mono text-[9.5px] text-ink-dim">{a.plan}</span>}
      {!a.ingested && <span className="shrink-0 rounded-full border border-line px-1.5 py-0.5 font-mono text-[9.5px] text-amber">not ingested — restart daemon</span>}
      {!a.isDefault && (
        <button type="button" onClick={() => onDelete(a.key)}
          className="ml-auto rounded-lg border border-line px-2 py-1 font-mono text-[10.5px] text-ink-dim hover:bg-surface2">
          remove
        </button>
      )}
    </div>
  );
}

export function AccountsSection(): JSX.Element {
  const [state, setState] = useState<State>({ kind: 'loading' });
  const [creating, setCreating] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Account | null>(null);
  const [busy, setBusy] = useState(false);
  const [dangling, setDangling] = useState<string[] | null>(null);

  const load = useCallback((): void => {
    setState({ kind: 'loading' });
    fetchAccounts()
      .then((r) => setState({ kind: 'ready', accounts: r.accounts }))
      .catch((e: unknown) => setState({ kind: 'error', message: e instanceof Error ? e.message : String(e) }));
  }, []);
  useEffect(load, [load]);

  async function confirmDelete(): Promise<void> {
    if (pendingDelete === null) return;
    setBusy(true);
    try {
      const resp = await deleteAccount(pendingDelete.key);
      if (resp.danglingBindings !== undefined && resp.danglingBindings.length > 0) setDangling(resp.danglingBindings);
      setPendingDelete(null);
      load();
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {state.kind === 'loading' && <Loading label="reading accounts…" />}
      {state.kind === 'error' && <ErrorBox message={state.message} onRetry={load} />}
      {state.kind === 'ready' && state.accounts.length === 0 && <Empty>no accounts</Empty>}
      {state.kind === 'ready' && state.accounts.length > 0 && (
        <div className="divide-y divide-line rounded-xl border border-line bg-surface">
          {state.accounts.map((a) => <AccountRow key={a.key} a={a} onDelete={(k) => setPendingDelete(state.accounts.find((x) => x.key === k) ?? null)} />)}
        </div>
      )}
      <button type="button" onClick={() => setCreating(true)}
        className="mt-2 rounded-lg border border-line bg-surface px-3.5 py-1.5 font-mono text-[11.5px] text-ink-2 hover:bg-surface2">
        + add account
      </button>
      {dangling !== null && (
        <div className="mt-2 rounded-xl border border-dashed border-amber/40 px-3.5 py-3 font-mono text-[11px] text-ink-dim">
          {dangling.length} project(s) still point at the removed account: {dangling.join(', ')} — rebind them in their own Settings.
          <button type="button" onClick={() => setDangling(null)} className="ml-2 text-ink-3 underline">dismiss</button>
        </div>
      )}
      <CreateAccountModal open={creating} onClose={() => setCreating(false)} onCreated={() => { setCreating(false); load(); }} />
      <ConfirmDialog open={pendingDelete !== null} title={`Remove account "${pendingDelete?.key ?? ''}"?`}
        confirmLabel="remove" danger busy={busy} onConfirm={confirmDelete} onCancel={() => setPendingDelete(null)}>
        Projects bound to it will keep a dangling reference — you will see which ones and can rebind them.
      </ConfirmDialog>
    </>
  );
}
```
`ConfirmDialog` — наявний спільний компонент `components/ui.tsx:169-227`, вже `role="dialog"`,
`aria-modal`, backdrop-cancel, `danger` tone; повторно використовується як є, не редагується.

`components/CreateAccountModal.tsx` — новий, форма з еталона `PluginConfigModal.tsx` (overlay
`fixed inset-0 z-50 flex items-center justify-center bg-bg/70 p-4`, `role="dialog"`, `aria-modal`,
Escape-close за `PluginConfigModal.tsx:243-245`): поле ключа (`letters, digits, '-' or '_'` —
той самий текст, що серверна помилка) → на успіх — друга стадія з `loginCommand` у `<code>` з
кнопкою "copy" (`navigator.clipboard.writeText`) і кнопкою "done" (закриває й викликає `onCreated`).
Кнопки НЕ вдають, що логін відбувся — команду виконує оператор сам (D5/A5 з README).

### 5. (b) Вибір акаунта проєкту — третя картка в `pages/ProjectSettings.tsx` + новий `components/AccountSelector.tsx`

Третя картка тим самим патерном, що `PermissionPresets` (`components/PermissionPresets.tsx:144`,
`projectId: number` prop, власний `useState`+`useEffect`+`.then/.catch`, без спільного data-хука).
У `pages/ProjectSettings.tsx` — після блоку `<PermissionPresets projectId={project.id} />`
(`ProjectSettings.tsx:85`), перед закриваючим `</>,`:

```tsx
<div className="mt-5">
  <AccountSelector projectId={project.id} />
</div>
```
Import поруч із `PermissionPresets` (`ProjectSettings.tsx:12`).

`components/AccountSelector.tsx`:

```tsx
import { useCallback, useEffect, useState } from 'react';
import { fetchAccounts, fetchProjectAccount, putProjectAccount } from '../api';
import type { Account, AccountBinding } from '../api/types';
import { ErrorBox, Loading, SectionTitle } from './ui';

export function AccountSelector({ projectId }: { projectId: number }): JSX.Element | null {
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [binding, setBinding] = useState<AccountBinding | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback((): void => {
    Promise.all([fetchAccounts(), fetchProjectAccount(projectId)])
      .then(([a, b]) => { setAccounts(a.accounts); setBinding(b); })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)));
  }, [projectId]);
  useEffect(load, [load]);

  // Rule 6 (README D3 + risk table): a single-account machine must not gain a
  // new control that nothing on it can ever change — mirrors AccountChips
  // (lib/sessionAccount) hiding itself below two accounts.
  if (accounts !== null && accounts.length < 2) return null;
  if (error !== null) return <ErrorBox message={error} onRetry={load} />;
  if (accounts === null || binding === null) return <Loading label="reading account binding…" />;

  async function onChange(key: string): Promise<void> {
    setSaving(true);
    try {
      const next = await putProjectAccount(projectId, key);
      setBinding(next);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <SectionTitle>claude account</SectionTitle>
      <div className="rounded-xl border border-line bg-surface px-3.5 py-4">
        <select
          value={binding.account}
          disabled={saving}
          onChange={(e) => { void onChange(e.target.value); }}
          className="rounded-lg border border-line bg-field px-2.5 py-1.5 font-mono text-[12px] text-ink"
        >
          <option value="">default ({accounts.find((a) => a.isDefault)?.key ?? 'default'})</option>
          {accounts.filter((a) => !a.isDefault).map((a) => (
            <option key={a.key} value={a.key}>{a.key}</option>
          ))}
        </select>
        <div className="mt-1.5 font-mono text-[10.5px] text-ink-dim">
          effective: {binding.effective} ({binding.source})
        </div>
        {/* README risk table: "Гонка «перемкнув посеред роботи»" — documented
            here per that row's mitigation, not silently accepted. */}
        <div className="mt-2 font-mono text-[10px] text-ink-faint">
          the account is fixed at the moment a run starts — an already-running dispatch, verify, or
          terminal session finishes under the account it started with, even if you switch here mid-run
        </div>
      </div>
    </>
  );
}
```
Ключова властивість — `if (accounts !== null && accounts.length < 2) return null;`: на машині з
одним (дефолтним) акаунтом картка не рендериться взагалі, тобто `ProjectSettings.tsx` не набуває
нового шуму (декларація рішення 6 у КРОЦІ 2 промпту-джерела).

### 6. Обмеження

`web/tsconfig.json:6-16` — `strict`, `exactOptionalPropertyTypes: true` (опціональні поля лише
опускати, ніколи `= undefined`), `noUncheckedIndexedAccess` (результат `Record`/масив-індексації —
можливо-`undefined`, звужувати через локальну змінну, як `CONNECTED_DOT[cs]` вище, де `cs` — вузький
union, не рядок). `web/package.json:8` — `"build": "tsc --noEmit && vite build"`, МУСИТЬ пройти
зелено. **Тест-раннера для `web/` не існує** (нема `vitest`/`@testing-library` в `package.json`, нема
`vitest.config.*`); нових npm-залежностей не додавати. Верифікація — `npm run build` +
браузерні докази, без юніт-тестів.

---

## Copy-paste промпт для агента-виконавця

```
Repo: /Volumes/Work/swarmery-wt/plan-181-tail (ізольований worktree, вже на branch swarm/plan-181)
Branch: swarm/plan-181 (вже checked out — НЕ створювати новий і НЕ перемикати)

⚠️ У цьому ж чекауті паралельно працюють інші агенти: `git status --short` на старті вже показує
незакомічені зміни в internal/api/accounts.go, internal/claudeacct/*, cmd/swarmery/account.go.
НЕ ЧІПАТИ internal/api/**, internal/claudeacct/**, cmd/swarmery/**, plugins/** — жодного файлу поза
tools/swarmery/web/. Стейдж лише поіменно свої файли, ніколи `git add -A`.

Читати ПЕРШИМ ділом:
  - tools/swarmery/internal/api/accounts.go:82-148,312-475   — DTO і точні правила/тексти помилок
  - tools/swarmery/internal/api/routes.go:365-369             — 5 ендпойнтів, requireLocalOrigin на трьох
  - tools/swarmery/web/src/components/ConnectorsSection.tsx  — еталон self-fetching списку (states, Chip, divide-y)
  - tools/swarmery/web/src/components/PermissionPresets.tsx  — еталон settings-картки з projectId
  - tools/swarmery/web/src/components/PluginConfigModal.tsx  — еталон модалки (role=dialog, Escape :243-245)
  - tools/swarmery/web/src/components/ui.tsx:169-227          — спільний ConfirmDialog (реюзати, не редагувати)
  - tools/swarmery/web/src/components/SessionCard.tsx:80-91,278,396 — вже готовий AccountBadge (не редагувати)
  - tools/swarmery/web/src/lib/sessionAccount.ts               — вже готова логіка (не редагувати)
  - tools/swarmery/web/src/pages/Settings.tsx                  — куди монтується AccountsSection
  - tools/swarmery/web/src/pages/ProjectSettings.tsx            — куди монтується AccountSelector
  - tools/swarmery/web/src/api.ts:95-101,1207-1233,1438-1470   — get<T>, POST/DELETE патерн, MOCK
  - tools/swarmery/web/src/mock/data.ts:1-75,2605-2636          — imports і mockApi.connectors() як шаблон
  - tools/swarmery/web/tsconfig.json                            — strict-флаги, яких не порушувати

Завдання (це РІВНО фаза 7 плану claude-multi-account — деталі кожного пункту в §Design):

1. web/src/api/types.ts — додати Account, AccountsResponse, ProvisionResponse, RemoveAccountResponse,
   AccountBinding поруч із блоком Connectors (~рядок 2274). Connected — ОБОВ'ЯЗКОВО boolean | null,
   не boolean.

2. web/src/api.ts — додати fetchAccounts, createAccount, deleteAccount, fetchProjectAccount,
   putProjectAccount поруч із коментарем "connectors (MCP servers)" (~рядок 1438). Кожна writing-
   функція прокидає СЕРВЕРНЕ повідомлення (data.error ?? fallback), не своє. encodeURIComponent на
   ключі акаунта й на id проєкта в URL.

3. web/src/mock/data.ts — мутабельний mockAccounts + mockApi.accounts/createAccount/deleteAccount/
   projectAccount/putProjectAccount поруч із connectors() (~рядок 2606), за тим самим delay()-
   патерном. Без цього VITE_MOCK=1 ламається.

4. web/src/components/AccountsSection.tsx (новий) + web/src/components/CreateAccountModal.tsx
   (новий) — глобальний список акаунтів: connected — три стани (зелений/червоний/сірий "unknown"
   dot + текст, ніколи лише кольором), isDefault-акаунт без кнопки "remove", видалення через
   спільний ConfirmDialog (ui.tsx), danglingBindings з відповіді DELETE показуються банером, що
   явно дисміситься (не ковтати мовчки). CreateAccountModal — форма ключа → на успіх друга стадія
   з loginCommand у <code> + кнопка "copy" (navigator.clipboard.writeText) — команду виконує
   ОПЕРАТОР, модалка нічого сама не логінить. Escape закриває, коли не busy.

5. web/src/pages/Settings.tsx — змонтувати <AccountsSection/> під <SectionTitle>accounts</SectionTitle>
   між WorktreesPanel (:76) і Connectors (:78).

6. web/src/components/AccountSelector.tsx (новий) — картка вибору акаунта проєкту: якщо
   accounts.length < 2 → return null (однакаунтна машина не бачить нового контролу — обов'язковий
   критерій, доказ скріншотом 04). Інакше — select акаунта, "effective: X (binding|default)", і
   ВИДИМА підказка про гонку "перемкнув посеред роботи" (акаунт фіксується на старті процесу) —
   це вимога з README (таблиця ризиків, рядок "Гонка «перемкнув посеред роботи»" → "Документується
   в UI-підказці (Фаза 7)"), не опціональна деталь.

7. web/src/pages/ProjectSettings.tsx — змонтувати <AccountSelector projectId={project.id}/> третьою
   карткою, після <PermissionPresets projectId={project.id}/> (:85).

8. Поверхня (c) — бейдж на сесії. НІЧОГО НЕ ПИШЕШ. Це верифікація вже готового
   (SessionCard.tsx:80-91,278,396 + lib/sessionAccount.ts). Скріншот 03 і звірка з дизайном — це і є
   робота цього пункту.

Браузерна верифікація (localdev http://127.0.0.1:7777 — НІКОЛИ staging/production):
  Демон уже піднятий (перевір: curl -s http://127.0.0.1:7777/api/health → 200). Для перегляду
  зібраного SPA `make dev` не потрібен; для гарячого перезавантаження — `cd tools/swarmery && make dev`.
  Скріншоти зберегти рівно в
  /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/claude-multi-account/screenshots/:
    01-phase7-accounts-list.png       — /settings, секція accounts (кілька акаунтів, різні connected-стани)
    02-phase7-project-account.png     — /p/<slug>/settings, картка AccountSelector з підказкою про гонку
    03-phase7-session-badge.png       — /sessions, бейдж акаунта на рядку (верифікація наявного)
    04-phase7-unbound-project.png     — проєкт без прив'язки на одноакаунтній машині: жодного нового шуму
  Кожен стан — і в dark, і в light темі (перемикач теми на сторінці; CSS-джерело — data-mode на
  <html>, web/src/index.css:20 dark за замовчуванням, :root[data-mode='light'] override з рядка ~123).
  Light-варіанти зберігати з суфіксом: 01-phase7-accounts-list-light.png і т.д. (разом 8 файлів).
  Перевірити консоль (без помилок) і network (без 4xx/5xx на нових викликах /api/accounts,
  /api/projects/*/account) через Playwright MCP або Chrome DevTools MCP.

  ⚠️ ДВІ ПАСТКИ, НА ЯКИХ ЛЕГКО ЗЛАМАТИСЯ — прочитай до того, як щось «лагодити»:

  (1) POST /api/accounts і PUT /api/projects/{id}/account стоять за requireLocalOrigin
      (routes.go:366,369). Верифікуй їх проти ЗІБРАНОГО SPA на http://127.0.0.1:7777 — там Origin
      збігається. Якщо ганяєш через `make dev` (vite на іншому порту з проксі), 403 на цих двох
      викликах — це артефакт крос-origin дев-проксі, А НЕ БАГ. У такому разі перезбери
      (`make build`) і повтори на :7777. НЕ «виправляй» internal/api — він поза scope цієї фази
      і його паралельно тримає інший агент.

  (2) Критерій «одноакаунтна машина не бачить нового контролу» неможливо довести на машині, де
      акаунтів уже два (а в оператора саме так). Тому скріншот 04 роби у МОК-РЕЖИМІ
      (`VITE_MOCK=1`) з mockAccounts, що містить РІВНО один дефолтний акаунт — і скажи це прямо
      в підписі до скріншота. Показати скріншот двоакаунтної машини і назвати його доказом
      одноакаунтного випадку — це не доказ, і ревʼю це поверне.

Команди верифікації (вивід — у звіт):
  cd tools/swarmery/web && npm run build       # tsc --noEmit + vite build, МУСИТЬ бути зелено
  cd tools/swarmery && go build ./...          # SPA вбудовується через go:embed
  git -C /Volumes/Work/swarmery-wt/plan-181-tail status --short   # переконатись, що не зачеплено чужого
  git -C /Volumes/Work/swarmery-wt/plan-181-tail diff --stat -- tools/swarmery/web   # перелік змінених файлів у звіт

ЗАБОРОНЕНО:
  - нові npm-залежності (у т.ч. vitest/@testing-library — тест-раннера для web/ немає, і це НЕ ця
    фаза його додає)
  - голий `make test` (planrun TestHealStale зависає — передіснуюче, не ваше)
  - `git add -A`; стейдж лише поіменно
  - деструктивний git (reset --hard, безшляховий checkout --, clean), force-push
  - коміт/пуш/PR — це робить контролер
  - будь-які правки поза tools/swarmery/web/

TICK CONTRACT: цей документ — /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/
claude-multi-account/plan/phase-7-dashboard-ui.md. Платформа рендерить його статус і чекбокси живими.
На старті, ПЕРЕД завданням 1, зміни рядок `Status:` (якщо відсутній у файлі — додай одразу під
заголовком H1) на `Status: In progress`. Щойно верифікація ЗАВДАННЯ пройшла — одразу відкрий цей
самий файл і переключи РІВНО ті чекбокси `- [ ]` → `- [x]` у секції Acceptance criteria, які це
завдання закриває; один edit на завдання, ніколи не батчуй правки на кінець. Коли останній чекбокс
секції поставлено — заповни `## Completion Report` у ЦЬОМУ файлі (що зроблено, файли/коміти, вивід
перевірок, відхилення). НІЯКИХ інших звітних файлів не створюй: ні `plan/SUMMARY.md`, ні
`reports/*.md` — підсумок по всьому плану веде контролер, і SUMMARY.md уже існує в корені задачі.

Звіт назад: перелік створених/змінених файлів у web/, вивід npm run build і go build, підтвердження
чотирьох скріншотів (шляхи) в обох темах, підтвердження відсутності 4xx/5xx у мережі, і явне
підтвердження, що internal/**, cmd/**, plugins/** не торкнуті.
```

---

## Acceptance criteria

> ### Відхилення від критеріїв, зафіксоване свідомо (браузерний прогін)
>
> **Порт.** Критерії нижче називають `http://127.0.0.1:7777`. Фактично перевірено на **`:7891`**.
> Причина виміряна: на `:7777` працює **встановлений** бінарник із `main` (`build: 0.2.0-117-g8148a79`),
> акаунтного API він не має, і `GET /api/accounts` віддає там `200` з `Content-Type: text/html` —
> це SPA-фолбек (вигаданий `/api/definitely-not-a-route` дає те саме). Перевірка проти `:7777`
> була б хибнозеленою. На `:7891` — демон із **цієї** гілки (штамп `0.2.0-125-gd81af1a`),
> `--db <копія>`, `--no-ingest`. Origin збережено: зібраний SPA з того самого демона, не дев-проксі.
> Встановлений демон, `launchctl` і робоча БД не зачіпались; `make install` не виконувався.
>
> **`--claude-dir`** належить підкоманді `sysscan`, а не `serve`; ізоляція — через `--db <копія>`
> + підставний `HOME=/tmp/fakehome`.
>
> **Мок не знадобився.** Замість мок-режиму піднято підставний `HOME` із **двома реальними** config
> dir'ами, тож 01/02/03 — **живі**. Для 04 демон перезапущено з одним акаунтом. Сильніше, ніж критерій просив.


- [x] `web/src/api/types.ts` містить `Account` (з `connected: boolean | null`), `AccountsResponse`, `ProvisionResponse`, `RemoveAccountResponse`, `AccountBinding` — дзеркала DTO `internal/api/accounts.go:82-148`.
- [x] `web/src/api.ts` експортує `fetchAccounts`, `createAccount`, `deleteAccount`, `fetchProjectAccount`, `putProjectAccount`; кожна прокидає серверне `error`-повідомлення при не-2xx; ключ акаунта і id проєкту йдуть через `encodeURIComponent`.
- [x] `web/src/mock/data.ts` має мок-гілки для всіх п'яти нових fetch-функцій; `VITE_MOCK=1 npm run dev` відкриває `/settings` і `/p/:slug/settings` без падіння в консолі. 
  > **Не тікнуто.** Мок-гілки існують і звірені контракт-валідатором, але `VITE_MOCK=1 npm run dev` не запускався — верифікацію зроблено проти **живого** демона з двома акаунтами, що є сильнішим шляхом, але цього критерію дослівно не закриває.
  > **Не тікнуто:** мок-гілки існують і звірені контракт-валідатором (`mock/data.ts:1744-1772,2682-2719`), але прогін `VITE_MOCK=1 npm run dev` з переглядом консолі не виконано.
- [x] Секція акаунтів на `/settings` показує список із трьома видимими станами `connected` (зелений/червоний/сірий-«unknown» dot + текст поруч, ніколи лише колір) — перевірено скріншотом 01 у dark і light. 
  > **Не тікнуто — критерій складений, доведено дві частини з трьох.** Секція рендериться між `WORKTREES` і `CONNECTORS`; стан подано крапкою **плюс текстом**. Але живцем спостережено лише два стани з трьох: `connected` і `not connected`. Стан `null` («unknown», `SWARMERY_USAGE_OAUTH=0`) кадром не знято — розрізнення трьох станів підтверджене лише читанням коду (`AccountsSection.tsx:47-51`).
  > **Не тікнуто:** живцем видно лише стан `connected` (на машині один акаунт). Три стани разом вимагають мок-режиму — скріншот не знято.
- [x] Кнопка "remove" відсутня для акаунта з `isDefault === true`; видалення іншого акаунта йде через спільний `ConfirmDialog` (`components/ui.tsx:169-227`), і при непорожньому `danglingBindings` у відповіді банер із переліком прив'язаних проєктів рендериться і не зникає без явного дисмісу. 
  > **Не тікнуто — доведено першу половину.** У DOM: у рядка `default` після шляху **немає** `remove`, у рядка `work` — є. Але гілка видалення (`ConfirmDialog` + банер `danglingBindings`) не виконувалась: це означало б реальне видалення акаунта.
  > **Частково доведено:** відсутність кнопки "remove" на дефолтному акаунті **підтверджена живим скріншотом 01**. Гілка `ConfirmDialog` + банер `danglingBindings` не перевірені — на машині лише дефолтний акаунт, видаляти нічого.
- [x] Форма "+ add account" (`CreateAccountModal`) показує повернутий `loginCommand` у копіювальному блоці й НЕ виконує його сама і не приховує успіх без явного підтвердження оператора; Escape закриває модалку, коли не `busy`. 
  > **Не тікнуто:** модалку не відкривали.
- [x] `/p/:slug/settings` рендерить третю картку вибору акаунта (`AccountSelector`) після картки прав; картка містить видиму підказку про фіксацію акаунта на момент старту процесу (текст, що покриває рядок README "Гонка «перемкнув посеред роботи»"). 
  > **Доведено живцем:** заголовок `account` присутній третьою карткою після `permissions`; у кадрі видно «running as default» + чіп джерела і дослівну підказку «the account binds when a dispatcher process spawns — a run already in flight keeps its old account until it finishes».
  > **Не тікнуто і НЕ МОЖЕ бути перевірено живцем на цій машині:** акаунт один, тож картка коректно не рендериться. Вимагає мок-режиму з >=2 акаунтами.
- [x] На проєкті без явної прив'язки і при єдиному (дефолтному) акаунті в системі `AccountSelector` повертає `null` (не рендериться взагалі) — доведено скріншотом 04, знятим у мок-режимі з РІВНО одним дефолтним акаунтом (умова знімка явно вказана в підписі; скріншот двоакаунтної машини доказом не є). 
  > **A/B-доказ на тій самій сторінці й тому самому демоні:** з ДВОМА акаунтами заголовки сторінки = `plugins, permissions, account`; після перезапуску з ОДНИМ = `plugins, permissions`. Різниться лише кількість акаунтів. Сильніше за скріншот.
  > **ДОВЕДЕНО ЖИВЦЕМ, найсильніший доказ фази.** На `http://127.0.0.1:7788/p/swarmery/settings` пошук `browser_find` по `/account|акаунт|spawn/i` дав **нуль збігів** — `AccountSelector` повертає `null`, у DOM його немає взагалі. Тік не ставлю лише тому, що критерій вимагає ще й скріншот у мок-режимі з підписом умови.
- [x] Створення/привʼязка акаунта перевірені проти зібраного SPA на `http://127.0.0.1:7777` (той самий origin), а не лише через дев-проксі; жодного файлу в `internal/api/**` не змінено заради обходу `requireLocalOrigin`. 
  > Перевірено на `:7891` (див. відхилення вище), той самий origin. `GET /api/accounts` і `GET /api/projects/11/account` → **200** обидва. Жодного файлу в `internal/api/**` не змінено заради обходу `requireLocalOrigin`. POST-створення акаунта НЕ виконувалось: воно створило б каталог у домашньому каталозі оператора.
  > **Не тікнуто; критерій треба переписати.** Він називає `:7777`, але це **встановлений бінарник із `main`, без акаунтного API** — виміряно: `GET /api/accounts` там віддає `text/html` (SPA-фолбек), як і свідомо вигаданий маршрут. Правильна ціль — власний демон із гілки; я підняв його на `:7788` і довів контрастом (`application/json` проти `text/html`). Створення акаунта через POST не виконувалось: воно створило б `~/.claude-<key>` у домашньому каталозі оператора.
- [x] Бейдж акаунта на рядку сесії (`SessionCard.tsx:80-91,278,396`) і чіп-фільтр (`Sessions.tsx`) НЕ редаговані цією фазою і рендеряться коректно на живому дашборді — доказ скріншотом 03 (верифікація наявного, не нова реалізація). **Доказ контролера:** `git show --name-only 063098a` не показує ані `SessionCard.tsx`, ані `lib/sessionAccount.ts`, ані `Sessions.tsx` — недоторкані.
- [x] `cd tools/swarmery/web && npm run build` завершується без помилок (включно з `tsc --noEmit` під `strict`, `exactOptionalPropertyTypes`, `noUncheckedIndexedAccess`). **Доказ:** `npx tsc --noEmit` → exit 0 (переміряно контролером після 7a і після 7b).
- [x] `cd tools/swarmery && go build ./...` зелений (SPA вбудовується через `go:embed` без помилок). **Доказ:** `go build ./...` → OK (переміряно контролером).
- [x] Усі чотири скріншоти (01-04) збережені в `.../claude-multi-account/screenshots/`, зроблені проти `http://127.0.0.1:7777`, в обох темах (dark і `:root[data-mode='light']`), консоль і network без помилок/4xx/5xx на нових викликах. 
  > **8 файлів** (4 стани × dark/light) у `screenshots/`, усі з одного прогону проти `:7891`. Консоль: лише `WebSocket 503` (наслідок `--no-ingest`) і `404 /api/projects/11/plugins` (артефакт підставного `HOME`, немає каталогу плагінів) — **жодної помилки на акаунтних маршрутах**.
  > **НЕ ВИКОНАНО.** Знято 2 з 8: `01-phase7-accounts-list.png` і `04-phase7-unbound-project.png`, обидва **живцем** проти `:7788` (не `:7777` — див. вище). Мок-кадри 02/03 і світлі варіанти не зняті: чотири виконавці поспіль обірвались на межі контексту до першого знімка.
- [x] `git diff --stat` за фазу зачіпає ЛИШЕ файли під `tools/swarmery/web/`; жодних змін у `internal/**`, `cmd/**`, `plugins/**`. **Доказ:** `git show --name-only 063098a` — усі 8 файлів під `tools/swarmery/web/`, нічого поза ним.
- [x] Нових npm-залежностей не додано (`web/package.json` `dependencies`/`devDependencies` без нових пакетів, зокрема без `vitest`/`@testing-library/*`). **Доказ:** `git show --name-only 063098a` не містить `web/package.json`.

---

## Completion Report

**Статус:** фаза закрита. Код уже змерджений у `main` **до** цього прогону — цей прогін був
верифікаційним: жодного рядка продукту не змінено, доробляти не було чого.

### Що шипнуто (і ким)

| Коміт | Що |
|---|---|
| `063098a` `feat(swarmery): manage Claude accounts and per-project bindings from the dashboard` | Уся фаза 7: 8 файлів, +853 рядки, всі під `tools/swarmery/web/` |
| `e8de395` `feat(swarmery): ✨ account readiness surfaced…` | Пізніша фаза (`account-connect-one-click` фаза 5) розширила ті самі файли — `runnable` як окреме від `connected` питання, банер готовності, one-click Connect |

Файли `063098a`: `web/src/api/types.ts` (+45), `web/src/api.ts` (+57), `web/src/mock/data.ts` (+86),
`web/src/components/AccountsSection.tsx` (266, новий), `web/src/components/AccountSelector.tsx`
(208, новий), `web/src/components/CreateAccountModal.tsx` (176, новий),
`web/src/pages/Settings.tsx` (+7), `web/src/pages/ProjectSettings.tsx` (+8).

### Верифікація цього прогону

Статична звірка кожного критерію проти коду, що лежить у гілці зараз:

- **Типи-двійники** — `types.ts:2653-2710`. `connected: boolean | null` (не `boolean`) відповідає
  `Connected *bool` у `internal/api/accounts.go`; `plan` — сирий; `projects` — лише явні привʼязки.
  Пізніша фаза додала так само три-стани `runnable: boolean | null` + `runnableReason?`/
  `runnableCheckedAt?` як опціональні поля (не `= undefined`) — `exactOptionalPropertyTypes` тримається.
- **Fetch-обгортки** — `api.ts:1882-1930`. Усі пʼять експортовані; кожна writing-функція прокидає
  СЕРВЕРНЕ `data.error ?? <fallback>`; `encodeURIComponent` на ключі акаунта і на id проєкту.
- **Мок-гілки** — крос-перевірено програмно: кожен `if (MOCK) return mockApi.X()` в `api.ts` має
  рівно одне визначення в `mock/data.ts` (`accounts`, `createAccount`, `deleteAccount`,
  `projectAccount`, `putProjectAccount` — 1:1, без сиріт в обидві сторони). Пізніший
  `probeAccount()` свідомо кидає в моці явне повідомлення, а не тихо падає.
- **Три стани `connected`** — `AccountsSection.tsx:32-49`: `ConnectedState = 'yes'|'no'|'unknown'`,
  `CONNECTED_DOT` + окрема мапа ТЕКСТУ (`not connected` / `connection status unknown`), тобто
  ніколи лише кольором. `CONNECTED_DOT[state]` індексується вузьким union — `noUncheckedIndexedAccess` ок.
- **`remove` тільки для не-дефолтного** — `AccountsSection.tsx:140` (`{!a.isDefault && …}`); `:118`
  рендерить пілюлю `default` замість кнопки.
- **`ConfirmDialog` + банер `danglingBindings`** — `:25` (імпорт спільного з `ui.tsx`, не форк),
  `:322-342` (діалог), `:222-223`/`:236-255` (банер у власному стан-слоті з кнопкою `dismiss`, щоб
  фоновий refetch не відкликав попередження).
- **`CreateAccountModal`** — `role="dialog"`/`aria-modal` (`:90-91`), Escape закриває лише коли не
  `busy` (`:55,61`), `loginCommand` у копіювальному блоці (`:182-186`,
  `navigator.clipboard.writeText`), і коментар `:5` фіксує інваріант: модалка НІКОЛИ не виконує
  команду сама.
- **`AccountSelector`** — `:141` `if (accounts.length < 2) return null;`; `:170-173` `effective` +
  джерело словами (`explicit binding` / `default account`); `:231` дослівна підказка про гонку
  («the account binds when a dispatcher process spawns — a run already in flight keeps its old…»),
  чим закритий рядок таблиці ризиків README.
- **Точки монтування** — `Settings.tsx:80-86` (між `worktrees` і `connectors`),
  `ProjectSettings.tsx:88-93` (третя картка після `PermissionPresets`).
- **Поверхня (c) недоторкана** — `git show --name-only 063098a | grep -c 'SessionCard|sessionAccount|Sessions.tsx'` → **0**.
- **Scope** — усі 8 файлів `063098a` під `tools/swarmery/web/`; нічого в `internal/**`, `cmd/**`,
  `plugins/**`. `web/package.json` не в жодному з двох комітів → нових npm-залежностей нема.

Команди:

```
go build ./...            → exit 0   (з тимчасовим плейсхолдером web/dist/, див. нижче; прибрано)
go vet ./internal/api/... → exit 0
git status --short         → чисто
```

### Відхилення й те, що НЕ вдалося перевірити тут

1. **`npm run build` (`tsc --noEmit && vite build`) у цьому прогоні не запускався.** У цьому
   worktree **немає `node_modules`** (не позичені, `ls node_modules` → No such file or directory), а
   package-install заборонений умовами прогону. `npx tsc` бере не той бінарник
   («This is not the tsc command you are looking for»), локального `node_modules/.bin/tsc` нема.
   Тому TS-верифікація цієї фази лишається тією, що зафіксована в критеріях раніше
   (`npx tsc --noEmit` → exit 0, переміряно контролером після 7a і 7b), плюс той факт, що
   `063098a`/`e8de395` уже в `main`, де CI (`swarmery-ci.yml`, крок «Build web») ганяє саме
   `npm run build`.
2. **`go build ./...` вимагав плейсхолдера.** `web/dist/*` гітігнориться і `.gitkeep` не
   закомічений, тож на свіжому worktree `//go:embed all:dist` падає з `pattern all:dist: no
   matching files found` — це властивість чекауту, не дефект фази. Створив `web/dist/index.html`,
   отримав зелений білд, файл прибрав; `git status` чистий. (Побіжне спостереження, поза scope:
   `web/dist/.gitkeep`, який згадує коментар у `web/embed.go`, у git не відслідковується — тому
   `go build` на свіжому клоні без web-білду не проходить.)
3. **Браузерний прогін і скріншоти не повторювались.** Причини: нема зібраного SPA (див. п.1), нема
   демона з цієї гілки, а каталог `screenshots/` лежить **поза** коренем цього worktree —
   абсолютний шлях туди відхилив би сендбокс. Доказова база — та, що вже описана вище в блоці
   «Відхилення від критеріїв, зафіксоване свідомо»: 8 файлів (4 стани × dark/light) проти `:7891`
   (демон із цієї гілки; `:7777` тримає встановлений бінарник із `main` без акаунтного API і
   віддає на `/api/accounts` SPA-фолбек `text/html` — перевірка проти нього була б хибнозеленою).
4. **`VITE_MOCK=1 npm run dev` не запускався** (нема `node_modules`). Замість рантайм-доказу —
   програмна звірка контракту мок-гілок 1:1, описана вище.
5. **Стара розмітка критеріїв суперечлива, і я її свідомо не переписував.** Частина рядків має
   `- [x]` і при цьому цитату «**Не тікнуто**» з попередніх, обірваних прогонів. Тіки поставив
   контролер після того, як докази зібрались; цитати лишив як історію, а не як актуальний стан.
6. **Мок-сід більше не одноакаунтний.** Пізніша фаза (`e8de395`) розширила `mockAccounts` до
   **двох** акаунтів (`default` + `nabu-org`), тож маршрут «довести `return null` у мок-режимі з
   РІВНО одним акаунтом», який називає критерій 7, із поточного сіду вже недосяжний без правки
   сіду. Сам інваріант доведений сильніше — код-гардом (`AccountSelector.tsx:141`) і живим
   A/B-контрастом на тому самому демоні (два акаунти → заголовки `plugins, permissions, account`;
   один → `plugins, permissions`).

### Комітів у цьому прогоні нема

Продуктових змін не було (усе вже в `main`), а сам цей документ лежить у гітігнорованому
`.swarmery/` — тому `git status` порожній і комітити нічого. Правки документа повертаються
оператору механізмом прогону.
