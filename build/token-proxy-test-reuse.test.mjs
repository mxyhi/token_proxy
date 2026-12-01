import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { testReuse } from './token-proxy-test-reuse.mjs';

const repository = 'owner/token_proxy';
const main = 'a'.repeat(40);
const head = 'b'.repeat(40);
const tested = 'c'.repeat(40);
const workflow = 'd'.repeat(40);
const tree = 'e'.repeat(40);
const root = `repos/${repository}`;
const pullsPath = `${root}/commits/${main}/pulls?per_page=100`;
const runsPath = `${root}/actions/workflows/test.yml/runs?event=pull_request&head_sha=${head}&per_page=100`;
const jobsPath = `${root}/actions/runs/42/jobs?filter=latest&per_page=100`;
const runPath = `${root}/actions/runs/42`;

function fixture() {
  const run = {
    id: 42, run_attempt: 2, status: 'completed', conclusion: 'success',
    repository: { full_name: repository }, event: 'pull_request',
    path: '.github/workflows/test.yml', head_sha: head,
  };
  const job = name => ({ name, status: 'completed', conclusion: 'success' });
  const data = {
    [pullsPath]: [[{
      number: 7, merged_at: '2026-12-01T00:00:00Z', merge_commit_sha: main,
      base: { ref: 'main', repo: { full_name: repository } }, head: { sha: head },
    }]],
    [runsPath]: [{ workflow_runs: [run] }],
    [jobsPath]: [{ jobs: [job(`test-source (${tested}, ${workflow})`)] }, { jobs: [job('test (ubuntu-latest)')] }],
    [runPath]: [structuredClone(run)],
  };
  for (const sha of [main, tested, workflow]) {
    data[`${root}/git/commits/${sha}`] = [{ sha, tree: { sha: tree } }];
  }
  return {
    data, run,
    check: () => testReuse(repository, main, async path => {
      assert.ok(Object.hasOwn(data, path), `Unexpected API request ${path}`);
      return data[path];
    }),
  };
}

test('reuses a successful PR merge tree across squash commit IDs and paginated jobs', async () => {
  const f = fixture();
  assert.deepEqual(await f.check(), {
    reuse: true, runID: 42,
    reason: `Reuse PR #7 Test 42 attempt 2; tree ${tree}`,
  });
});

const fallbacks = {
  'direct push without PR': f => { f.data[pullsPath] = [[]]; },
  'unmerged PR': f => { f.data[pullsPath][0][0].merged_at = null; },
  'PR merged elsewhere': f => { f.data[pullsPath][0][0].base.ref = 'other'; },
  'different merge commit': f => { f.data[pullsPath][0][0].merge_commit_sha = head; },
  'ambiguous PR': f => { f.data[pullsPath][0].push(f.data[pullsPath][0][0]); },
  'missing Test run': f => { f.data[runsPath] = [{ workflow_runs: [] }]; },
  'failed latest run despite older pass': f => {
    f.data[runsPath].push({ workflow_runs: [{ ...f.run, id: 43, conclusion: 'failure' }] });
  },
  'latest rerun in progress': f => { f.run.status = 'in_progress'; },
  'wrong workflow': f => { f.run.path = '.github/workflows/other.yml'; },
  'wrong repository': f => { f.run.repository.full_name = 'other/repo'; },
  'wrong event': f => { f.run.event = 'push'; },
  'wrong PR head': f => { f.run.head_sha = tested; },
  'missing source record from old workflow': f => { f.data[jobsPath][0].jobs = []; },
  'duplicate source record': f => { f.data[jobsPath][0].jobs.push(f.data[jobsPath][0].jobs[0]); },
  'failed job on a later page': f => { f.data[jobsPath][1].jobs[0].conclusion = 'failure'; },
  'cancelled job': f => { f.data[jobsPath][1].jobs[0].conclusion = 'cancelled'; },
  'skipped job': f => { f.data[jobsPath][1].jobs[0].conclusion = 'skipped'; },
  'missing jobs': f => { f.data[jobsPath] = [{ jobs: [] }]; },
  'different actual tested source': f => { f.data[`${root}/git/commits/${tested}`][0].tree.sha = head; },
  'different workflow source': f => { f.data[`${root}/git/commits/${workflow}`][0].tree.sha = head; },
  'missing tree identity': f => { delete f.data[`${root}/git/commits/${tested}`][0].tree; },
  'rerun starts during verification': f => { f.data[runPath][0].run_attempt++; },
  'run cancelled during verification': f => { f.data[runPath][0].conclusion = 'cancelled'; },
};
for (const [name, change] of Object.entries(fallbacks)) {
  test(`runs the full suite for ${name}`, async () => {
    const f = fixture();
    change(f);
    assert.equal((await f.check()).reuse, false);
  });
}

test('every API read failure falls back to the full suite', async () => {
  const { data } = fixture();
  for (const failedPath of Object.keys(data)) {
    const result = await testReuse(repository, main, async path => {
      if (path === failedPath) throw new Error('API unavailable');
      return data[path];
    });
    assert.equal(result.reuse, false, failedPath);
  }
});

test('invalid release identity falls back without API access', async () => {
  let requests = 0;
  const api = () => { requests++; throw new Error('Unexpected API request'); };
  assert.equal((await testReuse(repository, 'main', api)).reuse, false);
  assert.equal((await testReuse('../repo', main, api)).reuse, false);
  assert.equal(requests, 0);
});

// Exercise the actual workflow conditions, especially GitHub's default skip
// propagation when the lookup fails or the reusable Test job is skipped.
const release = readFileSync(new URL('../.github/workflows/token-proxy-release.yml', import.meta.url), 'utf8');
const testCondition = release.match(/\n  test:\n[\s\S]*?if: \$\{\{ (.*?) \}\}/)[1];
const publishCondition = release.match(/\n  publish:\n[\s\S]*?if: >-\s+\$\{\{ ([\s\S]*?) \}\}/)[1];
function condition(expression, needs, cancelled = false) {
  return runInNewContext(expression.replaceAll('needs.test-reuse', 'needs["test-reuse"]'), {
    needs, cancelled: () => cancelled,
    github: { ref: 'refs/heads/main', repository: publishCondition.match(/github.repository == '([^']+)'/)[1] },
  });
}

test('lookup failure runs full tests, and only verified reuse skips them', () => {
  for (const result of ['success', 'failure', 'skipped', 'cancelled']) {
    for (const reuse of ['true', 'false', '']) {
      const needs = { 'test-reuse': { result, outputs: { reuse } } };
      assert.equal(condition(testCondition, needs), !(result === 'success' && reuse === 'true'));
      assert.equal(condition(testCondition, needs, true), false);
    }
  }
});

test('publishing requires tests or verified reuse plus all other successful checks', () => {
  for (const testResult of ['success', 'failure', 'skipped', 'cancelled']) {
    for (const lookup of ['success', 'failure']) {
      for (const reuse of ['true', 'false', '']) {
        const needs = {
          version: { result: 'success', outputs: { version: '0.2.3' } },
          'test-reuse': { result: lookup, outputs: { reuse } },
          test: { result: testResult }, build: { result: 'success' }, installer: { result: 'success' },
        };
        const allowed = testResult === 'success' ||
          (testResult === 'skipped' && lookup === 'success' && reuse === 'true');
        assert.equal(condition(publishCondition, needs), allowed);
        assert.equal(condition(publishCondition, needs, true), false);
        for (const job of ['version', 'build', 'installer']) {
          const failed = structuredClone(needs);
          failed[job].result = 'failure';
          assert.equal(condition(publishCondition, failed), false);
        }
        needs.version.outputs.version = '';
        assert.equal(condition(publishCondition, needs), false);
      }
    }
  }
});
