// Shared world for swarmery-link's tests. The test kit has no file system or
// network beneath the plugin, so the token file and the daemon are answered
// here. Not imported by register.ts, so it never loads in a session.

import type { Args, On } from 'claude-code'
import { type MockClock, mock } from 'claude-code/testing'
import { parseToken } from './lib/client'
import { SIG_HEADER, requestTarget, signRequest, signResponse } from './lib/sig'

export const HOME = '/home/dev'
export const TOKEN_PATH = `${HOME}/.swarmery/link-token`
export const TOKEN = 'a'.repeat(64)
export const SESSION_ID = 'efaa9b56-306f-48b7-bba8-51c5ffa08f79'
export const CWD = '/work/apps/main-app'
export const START = { cwd: CWD, surface: null, isInteractive: false } as const

/** `$.session.usage()` after turn 1 (testdata/fixtures/mods/session-usage.json, M2). */
export const USAGE_AFTER_TURN_1 = {
  startedAt: 1791920751978,
  context: { tokens: 32108, window: 1000000, percent: 3 },
  rateLimits: [
    { kind: 'five_hour', percentUsed: 9, resetsAt: '2026-10-13T20:20:00.000Z' },
    { kind: 'seven_day', percentUsed: 48, resetsAt: '2026-10-17T14:00:00.000Z' },
  ],
  cost: { usd: 0.0043368899999999995 },
}

export type Request = {
  readonly url: string
  readonly method: string | undefined
  readonly headers: Readonly<Record<string, string>>
  /** The token the request's signature verifies under (one of the world's token reads), or undefined. */
  readonly signedWith: string | undefined
  readonly body: { readonly events: ReadonlyArray<Readonly<Record<string, unknown>>> }
}

export type World = {
  /** The token file's text per read, in order; the last repeats. Absent: no file. */
  readonly tokens?: readonly string[]
  /**
   * The daemon's answer per request, in order; the last repeats. A status is a
   * response, `throw` a connection that fails, `hang` a daemon that accepts
   * the connection and never answers. Default: 202.
   */
  readonly replies?: ReadonlyArray<number | 'throw' | 'hang'>
  /**
   * The daemon's answer per GET /api/link/commands, in order; the last repeats.
   * A command is a 200 carrying it. Default: `hang` (a poll held open forever).
   */
  readonly polls?: ReadonlyArray<PollReply>
  /** The status per POST /api/link/commands/{id}/ack, in order; the last repeats. Default: 204. */
  readonly ackReplies?: ReadonlyArray<number | 'throw'>
  /**
   * The engine beneath answers `$.prompt.submit` with `{ drop: submitDrop }`.
   * (A test hook that throws is skipped by the kit, so a rejection cannot be
   * staged here; a drop carries the same reason.) Absent: the prompt enters.
   */
  readonly submitDrop?: string
  /**
   * The model's answer per `$.model.complete`, in order; the last repeats. A
   * string is an answered reply with that text, `hang` a call that never
   * settles, a `reason` an unanswered one, `{ text, afterMs }` an answer
   * that comes once the mock clock moved that far. Default: FORECAST_REPLY.
   */
  readonly models?: ReadonlyArray<ModelReply>
  /**
   * How the tool beneath ends each `tool.call`, in order; the last repeats.
   * `error` is a tool that reported an error (a red test run), `deny` a call
   * refused beneath. Default: `ok`, answered `{ result: 'ran' }`.
   */
  readonly tools?: ReadonlyArray<'ok' | 'error' | 'deny'>
  readonly now?: number
  /** What the plugin's `$.store` holds at the start. Default: nothing. */
  readonly store?: Readonly<Record<string, unknown>>
  /**
   * How the engine beneath answers each `session.send`, in order; the last
   * repeats. `{ result, afterMs }` settles once the mock clock moved that far.
   * Default: delivered.
   */
  readonly sendReplies?: ReadonlyArray<SendReply>
  /** The engine's own tool.check verdict beneath the plugin. Default: `allow`. */
  readonly verdict?: { readonly decision: 'allow' | 'ask' | 'deny'; readonly reason?: string }
  /** The daemon's answer per POST /api/link/permission, in order; the last repeats. Default: 204. */
  readonly permissionReplies?: ReadonlyArray<PermissionReply>
  /** The daemon's answer per GET /api/link/permission/{id}, in order; the last repeats. Default: `hang`. */
  readonly permissionPollReplies?: ReadonlyArray<PermissionReply>
  /** The daemon's answer per DELETE /api/link/permission/{id}, in order; the last repeats. Default: 204. */
  readonly permissionCancelReplies?: ReadonlyArray<PermissionReply>
  /**
   * The daemon's answer per GET /api/link/plan, in order; the last repeats. A
   * view is a 200 carrying it. Default: 204 (no plan).
   */
  readonly plans?: ReadonlyArray<PlanGetReply>
  /**
   * The daemon's answer per POST /api/link/plan/<action>, in order per action;
   * the last repeats. Default: 200 with the last view a GET served (select,
   * tick), 202 (run, drift).
   */
  readonly planPosts?: Readonly<Partial<Record<PlanActionName, ReadonlyArray<PlanPostReply>>>>
  /** The label per `$.model.classify`, in order; the last repeats. Default: `on-phase`. */
  readonly classify?: ReadonlyArray<string | 'throw' | 'hang'>
  /** The person's pick per `$.ui.ask` (its AskUserQuestion call), in order; the last repeats. Default: the first option. */
  readonly asks?: readonly string[]
  /** False: `$.ui.open` leaves the pane waiting undrawn (a narrow terminal). Default: placed. */
  readonly isPanePlaced?: boolean
  /**
   * How the fake daemon signs its responses: `valid` with the key the request
   * was signed with, `none` (no signature header: a listener that is not the
   * daemon), `wrong` (a signature under another key). Default: `valid`.
   */
  readonly responseSig?: 'valid' | 'none' | 'wrong'
}

/** A status alone (empty body), a status with a JSON body, a failed connection, or a daemon that never answers. */
export type PermissionReply = number | 'throw' | 'hang' | { readonly status: number; readonly body: Readonly<Record<string, unknown>> }

export type PermissionCall = {
  readonly url: string
  readonly method: string | undefined
  readonly authorization: string | undefined
  /** The token the request's signature verifies under, or undefined. */
  readonly signedWith: string | undefined
  readonly body: Readonly<Record<string, unknown>> | undefined
  readonly at: number
}

export type SendResult = { readonly isDelivered: true } | { readonly isDelivered: false; readonly reason: string }

/** A send's result, or one that settles once the mock clock moved `afterMs`. */
export type SendReply = SendResult | { readonly result: SendResult; readonly afterMs: number }

export type SendSeen = { readonly to: unknown; readonly text: string; readonly origin: unknown; readonly agentId: string | undefined }

export type PlanActionName = 'select' | 'tick' | 'run' | 'drift'

export type PlanGetReply = number | 'throw' | 'hang' | { readonly view: Readonly<Record<string, unknown>> }

export type PlanPostReply = number | 'hang' | { readonly status: number; readonly body: Readonly<Record<string, unknown>> }

/** A request to /api/link/plan*, its JSON body parsed. */
export type PlanCall = {
  readonly url: string
  readonly method: string | undefined
  readonly authorization: string | undefined
  /** The token the request's signature verifies under, or undefined. */
  readonly signedWith: string | undefined
  readonly body: Readonly<Record<string, unknown>> | undefined
}

export type Asked = { readonly question: string; readonly header: string | undefined; readonly options: readonly string[] }

export type ModelReply =
  | string
  | 'hang'
  | { readonly reason: 'api-error' | 'empty-reply' | 'aborted' }
  | { readonly text: string; readonly afterMs: number }

/** A model reply that parses: one file, tests pass, 4 steps, 0.7 confidence. */
export const FORECAST_REPLY = '{"files":["src/a.ts"],"testsPass":true,"steps":4,"confidence":0.7}'

/** The usage every staged model reply reports. */
export const MODEL_USAGE = { input_tokens: 180, output_tokens: 40, cache_read_input_tokens: 0, cache_creation_input_tokens: 0 } as const

export type ModelCall = {
  readonly model: string
  readonly prompt: string
  readonly system: string | undefined
  readonly maxTokens: number | undefined
}

export type WireCommand = { readonly id: number; readonly kind: string; readonly payload: Readonly<Record<string, unknown>> }

export type PollReply = number | 'throw' | 'hang' | { readonly command: WireCommand }

export type Poll = {
  readonly url: string
  readonly method: string | undefined
  readonly authorization: string | undefined
  /** The token the request's signature verifies under, or undefined. */
  readonly signedWith: string | undefined
  readonly at: number
}

export type AckSent = { readonly url: string; readonly body: { readonly result: string; readonly message?: string } }

export type Submitted = { readonly text: string; readonly asUser: boolean }

export type Recorded = {
  readonly clock: MockClock
  readonly requests: Request[]
  readonly logs: string[]
  /** The log lines meant for the transcript (not `to: 'debug'`). */
  readonly shown: string[]
  /** How many times the token file was read. */
  readonly tokenReads: () => number
  /** What reached the engine's own tool.check beneath the plugin. */
  readonly checks: unknown[]
  /** Every GET to the command endpoint, with the mock clock's time it was made. */
  readonly polls: Poll[]
  readonly acks: AckSent[]
  /** The turnId of every `$.turn.abort`. */
  readonly aborts: string[]
  readonly submits: Submitted[]
  /** What `$.session.id()` and `$.session.cwd()` answer from now on, as after a `/clear`. */
  readonly moveTo: (sessionId: string, cwd?: string) => void
  /** Every `$.model.complete` that reached the engine beneath the plugin. */
  readonly modelCalls: ModelCall[]
  /** Every POST /api/link/permission, with the mock clock's time it was made. */
  readonly permissionPosts: PermissionCall[]
  /** Every GET /api/link/permission/{id}, with the mock clock's time it was made. */
  readonly permissionPolls: PermissionCall[]
  /** Every DELETE /api/link/permission/{id}, with the mock clock's time it was made. */
  readonly permissionCancels: PermissionCall[]
  /** Every `$.ui.status` text, undefined for a clear. */
  readonly statuses: Array<string | undefined>
  /** Every `$.ui.notice`. */
  readonly notices: Array<{ readonly toolUseId: string; readonly text: string | undefined }>
  /** The tool of every `tool.call` that reached the engine beneath the plugin. */
  readonly calls: string[]
  /** The plugin's `$.store`, as the engine beneath keeps it. */
  readonly store: Map<string, unknown>
  /** Every `$.store` call, in order: `get <key>`, `set <key>`, `delete <key>`, `keys`. */
  readonly storeOps: string[]
  /** Every `session.send` that reached the engine beneath the plugin. */
  readonly sends: SendSeen[]
  /** Every request to /api/link/plan*. */
  readonly planCalls: PlanCall[]
  /** Every `$.model.classify`: its text and labels. */
  readonly classifyCalls: Array<{ readonly text: string; readonly labels: readonly string[] }>
  /** Every `$.command.register`. */
  readonly commands: Array<{ readonly name: string; readonly argumentHint?: string | undefined }>
  /** Every `$.ui.open`: the pane's id and title. */
  readonly panes: Array<{ readonly id: string; readonly title: string | undefined }>
  readonly toasts: string[]
  /** Every `$.ui.copy`'s text. */
  readonly copies: string[]
  /** Every question `$.ui.ask` put to the person. */
  readonly asked: Asked[]
}

const PLAN = '/api/link/plan'

type FetchEvent = Args<'http.fetch'>

/**
 * A request body as text. Newer engines type `init.body` as `string | { base64 }`;
 * the module only ever sends strings, a base64 body is decoded for completeness.
 */
const bodyText = (body: unknown): string | undefined => {
  if (typeof body === 'string') return body
  if (typeof body === 'object' && body !== null && typeof (body as { base64?: unknown }).base64 === 'string') return atob((body as { base64: string }).base64)
  return undefined
}

/** A request body parsed as JSON, or undefined when there is none. */
const parseBody = (body: unknown): Readonly<Record<string, unknown>> | undefined => {
  const text = bodyText(body)
  return text === undefined ? undefined : (JSON.parse(text) as Readonly<Record<string, unknown>>)
}

/**
 * What `next(e)` resolves to on `ui.render` beneath the plugins: the engine's
 * own component, drawn with the original props. An AskUserQuestion tree must
 * hold exactly one such node, or the engine refuses it and draws its own.
 * From Claude Code 2.1.337 the engine assigns `ref` itself (an opaque handle),
 * so tests match the node by `type` only, never by `ref`.
 */
export const ENGINE_DRAWING = { type: 'engine', ref: 0 } as const

const COMMANDS = '/api/link/commands'
const PERMISSION = '/api/link/permission'

const pick = <T>(list: readonly T[] | undefined, i: number, fallback: T): T =>
  list === undefined || list.length === 0 ? fallback : (list[Math.min(i, list.length - 1)] ?? fallback)

/**
 * Answers everything swarmery-link reads through `$` and the engine's bottom
 * of each event it hooks, and records the requests and log lines. Call before
 * the test's first `$` call.
 */
export const world = (on: On, w: World = {}): Recorded => {
  const requests: Request[] = []
  const logs: string[] = []
  const shown: string[] = []
  const checks: unknown[] = []
  const polls: Poll[] = []
  const acks: AckSent[] = []
  const aborts: string[] = []
  const submits: Submitted[] = []
  const modelCalls: ModelCall[] = []
  const permissionPosts: PermissionCall[] = []
  const permissionPolls: PermissionCall[] = []
  const permissionCancels: PermissionCall[] = []
  const statuses: Array<string | undefined> = []
  const notices: Array<{ readonly toolUseId: string; readonly text: string | undefined }> = []
  const calls: string[] = []
  const store = new Map<string, unknown>(Object.entries(w.store ?? {}))
  const storeOps: string[] = []
  const sends: SendSeen[] = []
  const planCalls: PlanCall[] = []
  const classifyCalls: Array<{ readonly text: string; readonly labels: readonly string[] }> = []
  const commands: Array<{ readonly name: string; readonly argumentHint?: string | undefined }> = []
  const panes: Array<{ readonly id: string; readonly title: string | undefined }> = []
  const toasts: string[] = []
  const copies: string[] = []
  const asked: Asked[] = []
  let planGets = 0
  const planPostCounts: Record<string, number> = {}
  let lastView: Readonly<Record<string, unknown>> | undefined
  let toolCalls = 0
  let reads = 0
  let sessionId: string = SESSION_ID
  let cwd: string = CWD
  const clock = mock.clock(on, { now: w.now ?? Date.parse('2026-10-13T10:00:00.000Z') })
  mock.env(on, { HOME })

  on('session.start', ($, e) => ({ cwd: e.cwd }))
  on('session.id', () => ({ value: sessionId }))
  on('session.cwd', () => ({ value: cwd }))
  on('session.usage', () => ({ value: USAGE_AFTER_TURN_1 }))
  on('fs.read', ($, e) => {
    if (e.path !== TOKEN_PATH) return { deny: `ENOENT: ${e.path}` }
    const text = w.tokens === undefined ? undefined : pick(w.tokens, reads, undefined)
    reads += 1
    return text === undefined ? { deny: `ENOENT: ${e.path}` } : { value: text }
  })
  /** A signed request's parameters, or undefined for any other Authorization. */
  const signature = (authorization: string | undefined): { readonly ts: number; readonly nonce: string; readonly sig: string } | undefined => {
    const m = /^Swarmery-HMAC ts=(\d+),nonce=([0-9A-Za-z_-]+),sig=([0-9a-f]{64})$/.exec(authorization ?? '')
    return m === null || m[1] === undefined || m[2] === undefined || m[3] === undefined ? undefined : { ts: Number(m[1]), nonce: m[2], sig: m[3] }
  }
  /** Which of the world's tokens the request was signed with (the daemon holds whichever the file had). */
  const keyOf = (e: FetchEvent): string | undefined => {
    const p = signature(e.init?.headers?.authorization)
    if (p === undefined) return undefined
    const keys = [...new Set((w.tokens ?? []).map(parseToken).filter((k): k is string => k !== undefined))]
    const target = requestTarget(e.url)
    return keys.find(k => signRequest(k, e.init?.method ?? 'GET', target, p.ts, p.nonce, bodyText(e.init?.body) ?? '') === p.sig)
  }
  /** The daemon's signature on an answer, as `responseSig` stages it. */
  const signed = (e: FetchEvent, result: unknown): unknown => {
    const r = result as { readonly value?: { readonly status: number; readonly text: string; readonly headers: Readonly<Record<string, string>> } }
    const p = signature(e.init?.headers?.authorization)
    const mode = w.responseSig ?? 'valid'
    if (r?.value === undefined || p === undefined || mode === 'none') return result
    const key = mode === 'wrong' ? 'w'.repeat(64) : keyOf(e)
    if (key === undefined) return result
    return { value: { ...r.value, headers: { ...r.value.headers, [SIG_HEADER]: signResponse(key, p.nonce, r.value.status, r.value.text) } } }
  }
  on('http.fetch', ($, e) => signed(e, serve(e)) as ReturnType<typeof serve>)
  const serve = (e: FetchEvent) => {
    if (e.url.includes(PERMISSION)) {
      const isCancel = e.init?.method === 'DELETE'
      const isPoll = !isCancel && e.url.includes(`${PERMISSION}/`)
      const made = isCancel ? permissionCancels : isPoll ? permissionPolls : permissionPosts
      const reply = isCancel
        ? pick<PermissionReply>(w.permissionCancelReplies, made.length, 204)
        : isPoll
          ? pick<PermissionReply>(w.permissionPollReplies, made.length, 'hang')
          : pick<PermissionReply>(w.permissionReplies, made.length, 204)
      made.push({
        url: e.url,
        method: e.init?.method,
        authorization: e.init?.headers?.authorization,
        signedWith: keyOf(e),
        body: parseBody(e.init?.body),
        at: clock.now(),
      })
      if (reply === 'hang') return new Promise<never>(() => undefined)
      if (reply === 'throw') return { deny: 'connect ECONNREFUSED 127.0.0.1:7777' }
      const status = typeof reply === 'number' ? reply : reply.status
      const text = typeof reply === 'number' ? '' : JSON.stringify(reply.body)
      return { value: { status, ok: status >= 200 && status < 300, headers: {}, text } }
    }
    if (e.url.includes(`${COMMANDS}/`)) {
      const status = pick(w.ackReplies, acks.length, 204)
      acks.push({ url: e.url, body: JSON.parse(bodyText(e.init?.body) ?? '{}') })
      if (status === 'throw') return { deny: 'connect ECONNREFUSED 127.0.0.1:7777' }
      return { value: { status, ok: status >= 200 && status < 300, headers: {}, text: '' } }
    }
    if (e.url.includes(`${COMMANDS}?`)) {
      const reply = pick<PollReply>(w.polls, polls.length, 'hang')
      polls.push({ url: e.url, method: e.init?.method, authorization: e.init?.headers?.authorization, signedWith: keyOf(e), at: clock.now() })
      if (reply === 'hang') return new Promise<never>(() => undefined)
      if (reply === 'throw') return { deny: 'connect ECONNREFUSED 127.0.0.1:7777' }
      if (typeof reply === 'number') return { value: { status: reply, ok: reply >= 200 && reply < 300, headers: {}, text: '' } }
      return { value: { status: 200, ok: true, headers: {}, text: JSON.stringify(reply.command) } }
    }
    if (e.url.includes(PLAN)) {
      const body = parseBody(e.init?.body)
      planCalls.push({ url: e.url, method: e.init?.method, authorization: e.init?.headers?.authorization, signedWith: keyOf(e), body })
      const respond = (status: number, json?: unknown) => ({
        value: { status, ok: status >= 200 && status < 300, headers: {}, text: json === undefined ? '' : JSON.stringify(json) },
      })
      const action = /\/api\/link\/plan\/(\w+)/.exec(e.url)?.[1]
      if (action === undefined) {
        const reply = pick<PlanGetReply>(w.plans, planGets, 204)
        planGets += 1
        if (reply === 'hang') return new Promise<never>(() => undefined)
        if (reply === 'throw') return { deny: 'connect ECONNREFUSED 127.0.0.1:7777' }
        if (typeof reply === 'number') return respond(reply)
        lastView = reply.view
        return respond(200, reply.view)
      }
      const n = planPostCounts[action] ?? 0
      planPostCounts[action] = n + 1
      const fallback: PlanPostReply = action === 'run' || action === 'drift' ? 202 : { status: 200, body: lastView ?? {} }
      const reply = pick<PlanPostReply>(w.planPosts?.[action as PlanActionName], n, fallback)
      if (reply === 'hang') return new Promise<never>(() => undefined)
      if (typeof reply === 'number') return respond(reply, reply >= 400 ? { error: `refused (${reply})` } : undefined)
      if (reply.status === 200) lastView = reply.body
      return respond(reply.status, reply.body)
    }
    const reply = pick(w.replies, requests.length, 202)
    requests.push({
      url: e.url,
      method: e.init?.method,
      headers: e.init?.headers ?? {},
      signedWith: keyOf(e),
      body: JSON.parse(bodyText(e.init?.body) ?? '{"events":[]}'),
    })
    if (reply === 'hang') return new Promise<never>(() => undefined)
    if (reply === 'throw') return { deny: 'connect ECONNREFUSED 127.0.0.1:7777' }
    return { value: { status: reply, ok: reply >= 200 && reply < 300, headers: {}, text: '{}' } }
  }
  on('ui.log', ($, e) => {
    logs.push(e.text)
    if (e.to !== 'debug') shown.push(e.text)
    return { value: undefined }
  })
  on('turn.start', ($, e) => ({ turnId: e.turnId }))
  on('turn.complete', ($, e) => ({ text: e.answer }))
  on('session.measure', ($, e) => ({ changed: e.changed }))
  on('session.end', ($, e) => ({ sessionId: e.sessionId }))
  on('ui.status', ($, e) => {
    statuses.push(e.text)
    return { value: undefined }
  })
  on('ui.notice', ($, e) => {
    notices.push({ toolUseId: e.tool_use_id, text: e.text })
    return { value: undefined }
  })
  on('tool.call', ($, e) => {
    calls.push(String(e.tool))
    if (e.tool === 'AskUserQuestion' && w.asks !== undefined) {
      // `$.ui.ask`: the dialog's answer, in the shape a tool.call hook answers it (M4);
      // only in a world that stages answers, so the approvals tests see the plain tool run
      const questions = (e as unknown as { readonly questions: ReadonlyArray<Readonly<Record<string, unknown>>> }).questions
      const q = questions[0] ?? {}
      const options = (Array.isArray(q.options) ? q.options : []).map(o => String((o as { readonly label?: unknown }).label))
      const question = String(q.question)
      const answer = pick(w.asks, asked.length, options[0] ?? '')
      asked.push({ question, header: typeof q.header === 'string' ? q.header : undefined, options })
      return { result: { questions, answers: { [question]: answer } } }
    }
    const outcome = pick(w.tools, toolCalls, 'ok')
    toolCalls += 1
    if (outcome === 'deny') return { deny: 'refused beneath' }
    if (outcome === 'error') return { isError: true, result: 'Exit code 1', text: 'Exit code 1' }
    return { result: 'ran' }
  })
  on('model.complete', ($, e) => {
    const reply = pick<ModelReply>(w.models, modelCalls.length, FORECAST_REPLY)
    modelCalls.push({ model: e.model, prompt: e.prompt, system: e.system, maxTokens: e.maxTokens })
    if (reply === 'hang') return new Promise<never>(() => undefined)
    if (typeof reply === 'string') return { value: { isAnswered: true, text: reply, usage: MODEL_USAGE } }
    if ('text' in reply) {
      const answer = { value: { isAnswered: true, text: reply.text, usage: MODEL_USAGE } } as const
      return clock.sleep(reply.afterMs).then(() => answer)
    }
    if (reply.reason === 'api-error') {
      return { value: { isAnswered: false, reason: 'api-error', status: 529, error: 'overloaded', usage: MODEL_USAGE } }
    }
    return { value: { isAnswered: false, reason: reply.reason, usage: MODEL_USAGE } }
  })
  on('tool.check', ($, e) => {
    checks.push(e)
    return w.verdict ?? { decision: 'allow' }
  })

  on('turn.abort', ($, e) => {
    aborts.push(e.turnId)
    return { value: undefined }
  })
  on('prompt.submit', ($, e) => {
    const origin = e.origin as { readonly asUser?: boolean }
    submits.push({ text: e.text, asUser: origin.asUser === true })
    return w.submitDrop !== undefined ? { drop: w.submitDrop } : { text: e.text }
  })

  // the plugin's own store, read back as JSON data the way the engine keeps it
  const copy = (value: unknown): unknown => (value === undefined ? undefined : JSON.parse(JSON.stringify(value)))
  on('store.get', ($, e) => {
    storeOps.push(`get ${e.key}`)
    return { value: copy(store.get(e.key)) }
  })
  on('store.set', ($, e) => {
    storeOps.push(`set ${e.key}`)
    store.set(e.key, copy(e.value))
    return { value: undefined }
  })
  on('store.delete', ($, e) => {
    storeOps.push(`delete ${e.key}`)
    store.delete(e.key)
    return { value: undefined }
  })
  on('store.keys', () => {
    storeOps.push('keys')
    return { value: [...store.keys()] }
  })
  on('session.send', ($, e) => {
    const reply = pick<SendReply>(w.sendReplies, sends.length, { isDelivered: true })
    sends.push({ to: e.to, text: e.text, origin: e.origin, agentId: e.agentId })
    if ('afterMs' in reply) return clock.sleep(reply.afterMs).then(() => reply.result)
    return reply
  })
  on('session.receive', ($, e) => ({ text: e.text }))
  on('model.classify', ($, e) => {
    const reply = pick(w.classify, classifyCalls.length, 'on-phase')
    classifyCalls.push({ text: e.text, labels: e.labels })
    if (reply === 'hang') return new Promise<never>(() => undefined)
    if (reply === 'throw') return { deny: 'api-error: overloaded' }
    return { value: reply }
  })
  on('command.register', ($, e) => {
    commands.push({ name: e.name, argumentHint: e.argumentHint })
    return { value: { command: e.name } }
  })
  on('ui.open', ($, e) => {
    panes.push({ id: e.id, title: e.title })
    return { value: w.isPanePlaced === false ? { isPlaced: false, reason: 'the terminal is 80 columns wide' } : { isPlaced: true } }
  })
  on('ui.toast', ($, e) => {
    toasts.push(e.text)
    return { value: undefined }
  })
  on('ui.copy', ($, e) => {
    copies.push(e.text)
    return { value: { isCopied: true } }
  })
  // the engine's own drawing of a component, beneath the plugin's render hooks
  on('ui.render', () => ENGINE_DRAWING)
  // the classic events `claimConflicts: ask` reads the permission mode from; nothing beneath decides
  on('classic.SessionStart', () => ({}))
  on('classic.UserPromptSubmit', () => ({}))
  on('classic.PostToolUse', () => ({}))
  on('classic.PostToolUseFailure', () => ({}))

  const moveTo = (id: string, dir: string = cwd): void => {
    sessionId = id
    cwd = dir
  }

  return {
    clock,
    requests,
    logs,
    shown,
    tokenReads: () => reads,
    checks,
    polls,
    acks,
    aborts,
    submits,
    moveTo,
    modelCalls,
    permissionPosts,
    permissionPolls,
    permissionCancels,
    statuses,
    notices,
    calls,
    store,
    storeOps,
    sends,
    planCalls,
    classifyCalls,
    commands,
    panes,
    toasts,
    copies,
    asked,
  }
}

/** Every event the recorded requests carried, in order. */
export const sent = (requests: readonly Request[]): ReadonlyArray<Readonly<Record<string, unknown>>> =>
  requests.flatMap(r => r.body.events)

/** Watches a hook call without awaiting it, so a test can see it is still pending. */
export const track = (pending: Promise<unknown>): { readonly isDone: () => boolean } => {
  let isDone = false
  void pending.then(
    () => {
      isDone = true
    },
    () => {
      isDone = true
    },
  )
  return { isDone: () => isDone }
}

/** A PlanView as GET /api/link/plan answers it: phase 2 of 3, one of four criteria done. */
export const PLAN_VIEW = {
  taskId: '2026-10-13-order-line-items',
  title: 'Order line items',
  url: 'http://127.0.0.1:7777/plans/2026-10-13-order-line-items',
  chosenBy: 'auto',
  phase: {
    id: 'phase-2',
    n: 2,
    title: 'Line-item CRUD',
    status: 'In progress',
    done: 1,
    total: 4,
    criteria: [
      { idx: 0, text: 'POST /orders/{id}/line-items creates a row', done: true, class: '' },
      { idx: 1, text: 'GET lists the line items in insert order', done: false, class: '' },
      { idx: 2, text: 'DELETE removes one and answers 204', done: false, class: '' },
      { idx: 3, text: 'deployed to staging', done: false, class: 'land' },
    ],
  },
  next: { id: 'phase-3', n: 3, title: 'Totals and tax' },
} as const

/** The AbovePrompt props of an idle terminal band with room to spare. */
export const BAND_PROPS = {
  hasSurvey: false,
  isCollapsed: false,
  isWorking: false,
  maxRows: 10,
  bodyColumns: 80,
  scroll: { offset: 0, bodyRows: 10 },
  view: {},
} as const

export const SURFACES = ['terminal', 'desktop', 'vscode', 'mobile'] as const

export const END = { reason: 'other', sessionId: SESSION_ID, resume: { sessionId: SESSION_ID } as never } as const

export const TURN = { text: 'say hi', turnId: 'turn-1' } as const
export const COMPLETE = {
  answer: 'hi',
  durationMs: 1200,
  isAborted: false,
  turnId: 'turn-1',
  reason: 'answer',
} as const
