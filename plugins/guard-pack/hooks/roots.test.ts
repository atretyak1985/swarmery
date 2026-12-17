import { expect, test } from 'claude-code/testing'
import { primaryCheckout, serviceRoot, serviceRootChoices } from './roots'
import { ROOT, world } from './testkit'

// The service root mirrors core's bin/service-root.sh step for step; these
// cases pin the steps the fence depends on (scripts/tests/service-root.test.sh
// pins the shell side on a real git worktree).

const PRIMARY = '/work/apps/main-app'
const WORKTREE = '/work/trees/main-app-phase-3'
const LEGACY = '/work/agent-workspace'
const CANDIDATE = `${PRIMARY}/.swarmery/workspace`
const LEGACY_WS = `${LEGACY}/main-app/workspace`

const facts = (existing: readonly string[], extra: Record<string, string> = {}) => ({
  projectDir: PRIMARY,
  primary: PRIMARY,
  workspaceRoot: LEGACY,
  agentProject: 'main-app',
  exists: (dir: string) => existing.includes(dir),
  ...extra,
})

test('service root step 1: SWARMERY_SERVICE_ROOT wins', async () => {
  expect(serviceRoot(facts([CANDIDATE, LEGACY_WS], { serviceRoot: '/data/svc' }))).toBe('/data/svc')
})

test('service root step 2: an existing .swarmery/workspace beats the legacy dir', async () => {
  expect(serviceRoot(facts([CANDIDATE, LEGACY_WS]))).toBe(CANDIDATE)
})

test('service root step 3: the legacy workspace is kept while it exists and .swarmery/workspace does not', async () => {
  expect(serviceRoot(facts([LEGACY_WS]))).toBe(LEGACY_WS)
})

test('service root step 4: nothing exists, the .swarmery/workspace candidate', async () => {
  expect(serviceRoot(facts([]))).toBe(CANDIDATE)
  expect(serviceRoot({ projectDir: PRIMARY, exists: () => false })).toBe(CANDIDATE)
})

test('a linked worktree resolves to the primary checkout', async () => {
  const dotGit = `gitdir: ${PRIMARY}/.git/worktrees/main-app-phase-3\n`
  expect(primaryCheckout(WORKTREE, dotGit, '../..\n')).toBe(PRIMARY)
  expect(primaryCheckout(WORKTREE, dotGit, undefined)).toBe(PRIMARY)
  expect(primaryCheckout(PRIMARY, undefined, undefined)).toBe(PRIMARY)
  expect(primaryCheckout(PRIMARY, 'not a gitdir line', undefined)).toBe(PRIMARY)
  expect(serviceRoot({ projectDir: WORKTREE, primary: primaryCheckout(WORKTREE, dotGit, '../..'), exists: () => false })).toBe(
    CANDIDATE,
  )
})

test('the fence opens every directory the service root can resolve to', async () => {
  expect(serviceRootChoices(facts([]))).toEqual([CANDIDATE, LEGACY_WS])
  expect(serviceRootChoices({ projectDir: PRIMARY, serviceRoot: '/data/svc' })).toEqual(['/data/svc'])
})

test("a session in a linked worktree may touch the primary checkout's service data", async ($, on) => {
  world(on, {
    files: {
      [`${ROOT}/.git`]: `gitdir: /work/apps/primary/.git/worktrees/feature\n`,
      '/work/apps/primary/.git/worktrees/feature/commondir': '../..\n',
    },
  })
  await $.session.start({ cwd: ROOT, surface: null, isInteractive: false })
  const inside = await $.tool.call({ tool: 'Read', file_path: '/work/apps/primary/.swarmery/workspace/working/x.md' })
  expect(inside.deny).toBeUndefined()
  const rest = await $.tool.call({ tool: 'Read', file_path: '/work/apps/primary/src/index.ts' })
  expect(rest.deny).toBeDefined()
})
