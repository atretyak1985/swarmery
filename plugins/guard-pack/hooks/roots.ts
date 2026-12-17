// The session's allowed roots and the project config they come from. Pure:
// register.ts gathers the facts through `$` on session.start and hands them
// here as plain values.

import { isUnder, normalize, splitList } from './paths'

export type ProjectConfig = {
  /** The directory holding `.claude/project.json`. */
  readonly dir: string
  readonly json: Readonly<Record<string, unknown>>
}

export type GuardContext = {
  readonly cwd: string
  readonly root: string
  readonly home: string | undefined
  readonly project: ProjectConfig | undefined
  /** Normalized absolute directories a file tool may touch. */
  readonly roots: readonly string[]
  /** One line per declared root left out because it would widen the fence. */
  readonly ignored: readonly string[]
}

export type GuardOptions = {
  readonly isolation: boolean
  readonly redaction: boolean
  readonly prodGuard: boolean
  readonly agentOffer: boolean
  readonly deferHeavyTools: boolean
  readonly extraRoots: readonly string[]
}

/** What session.start reads through `$`, every field optional but cwd. */
export type SessionFacts = {
  readonly cwd: string
  readonly root?: string
  readonly home?: string
  readonly tmpdir?: string
  /** The legacy workspace root variable ({@link LEGACY_WORKSPACE_ENV}). */
  readonly workspaceRoot?: string
  readonly agentProject?: string
  /** SWARMERY_SERVICE_ROOT, the explicit service-root override. */
  readonly serviceRoot?: string
  /** The primary checkout behind the session root ({@link primaryCheckout}). */
  readonly primary?: string
  readonly project?: ProjectConfig
}

/**
 * The legacy variable naming the separate workspace tree. Read only to find a
 * project whose service data has not been moved into `.swarmery/` yet; the
 * one place outside core's service-root.sh that names it.
 */
export const LEGACY_WORKSPACE_ENV = 'AGENT_WORKSPACE_ROOT'

/**
 * The primary checkout behind `dir`, from the text of `<dir>/.git` and of the
 * `commondir` file in the git dir it points at. A linked worktree's `.git` is
 * a file `gitdir: <primary>/.git/worktrees/<name>`, whose `commondir` names
 * the shared `.git`; the primary checkout is that directory's parent. Any
 * other shape (a `.git` directory, no `.git`, unreadable text) answers `dir`.
 */
export const primaryCheckout = (dir: string, dotGit: unknown, commondir: unknown): string => {
  const base = normalize(dir, '/', undefined)
  if (typeof dotGit !== 'string') return base
  const m = /^gitdir:\s*(.+?)\s*$/m.exec(dotGit)
  if (m === null || m[1] === undefined) return base
  const gitDir = normalize(m[1], base, undefined)
  let common: string | undefined
  if (typeof commondir === 'string' && commondir.trim() !== '') common = normalize(commondir.trim(), gitDir, undefined)
  else {
    const at = gitDir.lastIndexOf('/worktrees/')
    if (at > 0) common = gitDir.slice(0, at)
  }
  if (common === undefined || common === gitDir) return base
  const parent = common.slice(0, common.lastIndexOf('/'))
  return parent === '' ? '/' : parent
}

/** The service-root inputs: the facts above plus which directories exist. */
export type ServiceRootFacts = Pick<SessionFacts, 'workspaceRoot' | 'agentProject' | 'serviceRoot' | 'primary'> & {
  /** The project directory the session runs in. */
  readonly projectDir: string
  readonly exists: (dir: string) => boolean
}

/**
 * Where the project's service data lives, by the same four steps, in the same
 * order, as core's `bin/service-root.sh`:
 * 1. SWARMERY_SERVICE_ROOT, when set;
 * 2. `<primary checkout>/.swarmery/workspace`, when it exists;
 * 3. `<legacy workspace root>/<AGENT_PROJECT>/workspace`, when both are set
 *    and it exists;
 * 4. otherwise the step-2 candidate.
 */
export const serviceRoot = (f: ServiceRootFacts): string => {
  if (nonEmpty(f.serviceRoot)) return normalize(f.serviceRoot, f.projectDir, undefined)
  const candidate = serviceCandidate(f)
  if (f.exists(candidate)) return candidate
  const legacy = legacyWorkspace(f)
  if (legacy !== undefined && f.exists(legacy)) return legacy
  return candidate
}

const serviceCandidate = (f: Pick<ServiceRootFacts, 'primary' | 'projectDir'>): string =>
  normalize('.swarmery/workspace', nonEmpty(f.primary) ? f.primary : f.projectDir, undefined)

const legacyWorkspace = (f: Pick<ServiceRootFacts, 'workspaceRoot' | 'agentProject' | 'projectDir'>): string | undefined =>
  nonEmpty(f.workspaceRoot) && nonEmpty(f.agentProject) && isSegment(f.agentProject.trim())
    ? normalize(`${f.workspaceRoot}/${f.agentProject.trim()}/workspace`, f.projectDir, undefined)
    : undefined

/**
 * Every directory {@link serviceRoot} can answer for these facts, in step
 * order. The fence cannot see which of them exist, and a directory that does
 * not exist yet is the one the first write creates, so it opens all of them.
 */
export const serviceRootChoices = (f: Omit<ServiceRootFacts, 'exists'>): string[] => {
  if (nonEmpty(f.serviceRoot)) return [serviceRoot({ ...f, exists: () => false })]
  const legacy = legacyWorkspace(f)
  return unique([serviceCandidate(f), ...(legacy !== undefined ? [legacy] : [])])
}

const flag = (value: unknown, fallback: boolean): boolean =>
  typeof value === 'boolean' ? value : fallback

export const parseOptions = (options: Readonly<Record<string, unknown>>): GuardOptions => ({
  isolation: flag(options.isolation, true),
  redaction: flag(options.redaction, true),
  prodGuard: flag(options.prodGuard, true),
  agentOffer: flag(options.agentOffer, false),
  deferHeavyTools: flag(options.deferHeavyTools, false),
  extraRoots: typeof options.extraRoots === 'string' ? splitList(options.extraRoots) : [],
})

const isRecord = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)

/** A project.json's text as config, or undefined when it is not a JSON object. */
export const parseProject = (dir: string, text: unknown): ProjectConfig | undefined => {
  if (typeof text !== 'string') return undefined
  try {
    const json: unknown = JSON.parse(text)
    return isRecord(json) ? { dir, json } : undefined
  } catch {
    return undefined
  }
}

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((s): s is string => typeof s === 'string' && s.trim() !== '') : []

const unique = (paths: readonly string[]): string[] => [...new Set(paths)]

const nonEmpty = (s: string | undefined): s is string => s !== undefined && s.trim() !== ''

/** Temp roots, spelled both ways macOS reaches them (`/tmp` → `/private/tmp`). */
const tmpRoots = (tmpdir: string | undefined): string[] => {
  const out = ['/tmp', '/private/tmp']
  if (tmpdir !== undefined && tmpdir.startsWith('/')) {
    out.push(tmpdir)
    if (tmpdir.startsWith('/var/')) out.push(`/private${tmpdir}`)
  }
  return out
}

const sameDir = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase()

/**
 * Why a declared root would widen the fence past the project, or undefined
 * when it may stay: the file-system root, the home directory or a directory
 * above it, or a directory above one of `anchors` (the project directory and
 * the session root). Every path is already normalized.
 */
const widening = (dir: string, home: string | undefined, anchors: readonly string[]): string | undefined => {
  if (dir === '/') return 'is the file-system root'
  if (home !== undefined && isUnder(home, dir)) {
    return sameDir(home, dir) ? 'is the home directory' : 'contains the home directory'
  }
  const below = anchors.find(a => isUnder(a, dir) && !sameDir(a, dir))
  return below === undefined ? undefined : `contains the project directory ${below}`
}

/** A workspace name is one path segment: no separator, not `.` or `..`. */
const isSegment = (name: string): boolean => !name.includes('/') && name !== '.' && name !== '..'

/**
 * The roots: the session root and cwd; every directory the service root can
 * resolve to ({@link serviceRootChoices}), so a session in a linked worktree
 * reaches the primary checkout's `.swarmery/workspace`; with a project.json
 * its directory, every `repos[]` entry (relative to that directory) and the
 * legacy workspace `<legacy workspace root>/<AGENT_PROJECT or name>`; always
 * `~/.claude`, the temp dirs and `extraRoots` (relative to the project
 * directory).
 *
 * A declared root (`repos[]`, `extraRoots`) is dropped when it is `/`, the
 * home directory or a directory above it, or a directory above the project
 * directory or the session root; a project `name` that is not one path
 * segment adds no workspace root. A declaration can add the project's own
 * subtrees and its siblings, never a tree that holds the project or home.
 * Each drop is reported in `ignored`.
 */
export const buildContext = (facts: SessionFacts, options: GuardOptions): GuardContext => {
  const { cwd, home, project } = facts
  const root = facts.root ?? cwd
  const base = project?.dir ?? root
  const at = (p: string, from: string): string => normalize(p, from, home)
  const homeDir = nonEmpty(home) ? at(home, '/') : undefined

  const roots: string[] = [at(root, '/'), at(cwd, '/')]
  const ignored: string[] = []
  const anchors = unique([at(root, '/'), ...(project !== undefined ? [at(project.dir, '/')] : [])])
  const declare = (dir: string, from: string): void => {
    const why = widening(dir, homeDir, anchors)
    if (why === undefined) roots.push(dir)
    else ignored.push(`guard-pack: ignored root ${dir} from ${from} (${why})`)
  }

  if (project !== undefined) {
    roots.push(at(project.dir, '/'))
    for (const repo of strings(project.json.repos)) declare(at(repo, project.dir), 'repos[]')
  }
  const fromEnv = nonEmpty(facts.agentProject)
  const name = fromEnv
    ? facts.agentProject
    : typeof project?.json.name === 'string'
      ? project.json.name
      : undefined
  if (nonEmpty(facts.workspaceRoot) && nonEmpty(name)) {
    if (fromEnv || isSegment(name.trim())) roots.push(at(`${facts.workspaceRoot}/${name}`, base))
    else ignored.push(`guard-pack: ignored workspace root (project name ${JSON.stringify(name)} is not one path segment)`)
  }
  roots.push(
    ...serviceRootChoices({
      projectDir: at(root, '/'),
      primary: facts.primary,
      serviceRoot: facts.serviceRoot,
      workspaceRoot: facts.workspaceRoot,
      agentProject: facts.agentProject,
    }),
  )
  if (homeDir !== undefined) roots.push(`${homeDir}/.claude`)
  roots.push(...tmpRoots(facts.tmpdir).map(t => at(t, '/')))
  for (const extra of options.extraRoots) declare(at(extra, base), 'extraRoots')

  return { cwd, root, home, project, roots: unique(roots), ignored }
}

/** "a, b, c (+N more)" for a deny reason. */
export const describeRoots = (roots: readonly string[], max = 3): string => {
  const shown = roots.slice(0, max).join(', ')
  return roots.length > max ? `${shown} (+${roots.length - max} more)` : shown
}
