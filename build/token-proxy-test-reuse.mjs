import { execFile } from 'node:child_process';
import { appendFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const shaPattern = /^[0-9a-f]{40}$/;
const sourcePattern = /^test-source \(([0-9a-f]{40}), ([0-9a-f]{40})\)$/;

async function github(path) {
  const { stdout } = await exec('gh', ['api', '--paginate', '--slurp', path], {
    timeout: 30_000,
    maxBuffer: 8 * 1024 * 1024,
  });
  return JSON.parse(stdout);
}

// Every uncertainty falls back to the full suite. PR head_sha is NOT the
// synthetic merge commit checked out by pull_request workflows.
export async function testReuse(repository, mainSHA, api = github) {
  const full = reason => ({ reuse: false, reason });
  try {
    if (!/^[\w.-]+\/[\w.-]+$/.test(repository) || !shaPattern.test(mainSHA)) {
      return full('Invalid repository or release commit');
    }
    const root = `repos/${repository}`;
    const pulls = (await api(`${root}/commits/${mainSHA}/pulls?per_page=100`)).flat();
    const merged = pulls.filter(pr => pr.merged_at && pr.merge_commit_sha === mainSHA &&
      pr.base?.ref === 'main' && pr.base.repo?.full_name === repository);
    if (merged.length !== 1 || !shaPattern.test(merged[0].head?.sha)) {
      return full('No unique merged PR for this release commit');
    }
    const headSHA = merged[0].head.sha;
    const runs = (await api(`${root}/actions/workflows/test.yml/runs?event=pull_request&head_sha=${headSHA}&per_page=100`))
      .flatMap(page => page.workflow_runs).sort((a, b) => b.id - a.id);
    // Select the newest run before checking success, so an older pass cannot
    // hide a failure or a rerun still in progress.
    const run = runs[0];
    if (!run || run.status !== 'completed' || run.conclusion !== 'success' ||
        run.repository?.full_name !== repository || run.event !== 'pull_request' ||
        run.path !== '.github/workflows/test.yml' || run.head_sha !== headSHA ||
        !Number.isSafeInteger(run.id) || !Number.isSafeInteger(run.run_attempt)) {
      return full('Latest PR Test run is missing, incomplete or unsuccessful');
    }
    // latest includes successful jobs retained by a failed-jobs-only rerun.
    const jobs = (await api(`${root}/actions/runs/${run.id}/jobs?filter=latest&per_page=100`))
      .flatMap(page => page.jobs);
    if (jobs.length < 2 || jobs.some(job => job.status !== 'completed' || job.conclusion !== 'success')) {
      return full('PR Test jobs are incomplete or unsuccessful');
    }
    const sources = jobs.map(job => sourcePattern.exec(job.name)).filter(Boolean);
    if (sources.length !== 1) return full('PR Test has no unique source record');
    const [, testedSHA, workflowSHA] = sources[0];
    const commits = await Promise.all([...new Set([mainSHA, testedSHA, workflowSHA])].map(async sha => {
      const [commit] = await api(`${root}/git/commits/${sha}`);
      if (commit.sha !== sha || !shaPattern.test(commit.tree?.sha)) {
        throw new Error('Invalid commit identity');
      }
      return commit;
    }));
    if (commits.some(commit => commit.tree.sha !== commits[0].tree.sha)) {
      return full('PR tested source or workflow differs from the release tree');
    }
    // A rerun may have started during the API reads. Recheck before granting reuse.
    const [current] = await api(`${root}/actions/runs/${run.id}`);
    if (current.run_attempt !== run.run_attempt || current.status !== 'completed' ||
        current.conclusion !== 'success') {
      return full('PR Test changed during verification');
    }
    return {
      reuse: true,
      runID: run.id,
      reason: `Reuse PR #${merged[0].number} Test ${run.id} attempt ${run.run_attempt}; tree ${commits[0].tree.sha}`,
    };
  } catch {
    return full('Unable to verify PR Test evidence through GitHub API');
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const result = await testReuse(process.env.GITHUB_REPOSITORY, process.env.GITHUB_SHA);
  console.log(JSON.stringify(result));
  if (process.env.GITHUB_OUTPUT) {
    appendFileSync(process.env.GITHUB_OUTPUT, `reuse=${result.reuse}\nrun-id=${result.runID ?? ''}\n`);
  }
  if (process.env.GITHUB_STEP_SUMMARY) {
    appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${result.reason}\n`);
  }
}
