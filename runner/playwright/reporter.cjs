// Reports the progress of a run to the runner daemon, one JSON line per event.
// edgerunner/internal/runner/protocol (Progress) documents the lines.
const net = require('node:net');
const path = require('node:path');

const SOCKET = '/run/runnerd/progress.sock';
const ASSETS = '/qa';
// Terminal colours in Playwright's messages.
const COLOURS = /\u001b\[[0-9;]*m/g;

module.exports = class Reporter {
  constructor() {
    // Tests that were reported as final. A serial group runs its passed tests
    // again when a later one fails.
    this.counted = new Set();
    this.socket = net.connect(SOCKET);
    // Without a daemon the tests still run; it notices the missing lines.
    this.socket.on('error', () => {});
  }

  // Otherwise Playwright adds a reporter of its own.
  printsToStdio() {
    return true;
  }

  send(progress) {
    this.socket.write(`${JSON.stringify(progress)}\n`);
  }

  onBegin(_config, suite) {
    this.send({ kind: 'begin', total: suite.allTests().length });
  }

  onTestBegin(test, result) {
    this.send({ kind: 'test', ...describe(test, result) });
  }

  onTestEnd(test, result) {
    // It was stopped together with the run and has no outcome. The control
    // plane marks what never ended.
    if (result.status === 'interrupted') return;
    const error = result.errors[0];
    const status = statusOf(test, result);
    const final = !this.counted.has(test.id) && (status !== 'failed' || result.retry >= test.retries);
    if (final) this.counted.add(test.id);
    this.send({
      kind: 'test_end',
      ...describe(test, result),
      status,
      final,
      durationMs: result.duration,
      error: error && messageOf(error),
    });
  }

  onStdOut(chunk) {
    process.stdout.write(chunk);
  }

  onStdErr(chunk) {
    process.stderr.write(chunk);
  }

  // Errors outside of a test, such as a Test Spec that does not compile.
  onError(error) {
    process.stderr.write(`${messageOf(error)}\n`);
  }

  // Playwright waits for this before it exits.
  async onExit() {
    await new Promise((resolve) => {
      this.socket.once('close', resolve);
      this.socket.end();
      if (this.socket.destroyed) resolve();
    });
  }
};

function describe(test, result) {
  // The first parts are the file's root, the project and the file.
  const [, project, , ...titles] = test.titlePath();
  const file = path.relative(ASSETS, test.location.file);
  return {
    id: test.id,
    title: [project && `[${project}]`, ...titles].filter(Boolean).join(' › '),
    // The session of an exploratory run is not among the QA Assets.
    ...(file.startsWith('..') ? { file: '', line: 0 } : { file, line: test.location.line }),
    attempt: result.retry,
  };
}

function statusOf(test, result) {
  if (result.status === 'skipped') return 'skipped';
  if (result.status !== test.expectedStatus) return 'failed';
  return test.outcome() === 'flaky' ? 'flaky' : 'passed';
}

function messageOf(error) {
  return (error.message ?? error.value ?? 'unknown error').replace(COLOURS, '');
}
