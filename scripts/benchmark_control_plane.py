#!/usr/bin/env python3
"""Run bounded mixed-route/relay/backlog measurements on private PostgreSQL."""
import argparse
import datetime
import json
import math
import os
import platform
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--p95-ms', type=float, help='explicit warmed local-reference budget; omitted in correctness-only CI')
    args = parser.parse_args()
    if args.p95_ms is not None and (not math.isfinite(args.p95_ms) or not 1 <= args.p95_ms <= 60000):
        parser.error('p95-ms must be finite and 1..60000')
    output = args.output.resolve()
    if output.exists():
        parser.error('output exists; retain previous measurements and choose a new path')
    env = {k: v for k, v in os.environ.items() if not k.startswith('PG')}
    candidates = sorted(Path('/usr/lib/postgresql').glob('*/bin/initdb'), key=lambda p: int(p.parents[1].name), reverse=True)
    if candidates:
        env['PATH'] = str(candidates[0].parent) + os.pathsep + env['PATH']
    if os.geteuid() == 0 or any(not shutil.which(n, path=env.get('PATH')) for n in ('initdb', 'pg_ctl', 'psql', 'go')):
        print('BLOCKED: unprivileged identity and Go/PostgreSQL tools are required.')
        return 77
    revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
    dirty = subprocess.check_output(['git', 'status', '--porcelain'], cwd=ROOT, text=True).strip()
    output.parent.mkdir(parents=True, exist_ok=True)
    def run(*cmd, **kwargs):
        return subprocess.run(cmd, cwd=ROOT, env=env, timeout=kwargs.pop('timeout', 60), **kwargs)
    with tempfile.TemporaryDirectory(prefix='runstead-capacity-') as temporary:
        work = Path(temporary)
        data = work / 'data'
        service = work / 'services'
        service.write_text(f'[capacity-fixture]\nhost={work}\ndbname=postgres\n')
        service.chmod(0o600)
        env.update(PGSERVICEFILE=str(service), RUNTIME_TEST_PG_SERVICE='capacity-fixture',
                   RUNSTEAD_CAPACITY_OUTPUT=str(output), RUNSTEAD_CAPACITY_SOURCE=revision,
                   RUNSTEAD_CAPACITY_P95_MS=str(args.p95_ms or 0))
        shared = ['-L', env['RUNTIME_TEST_PG_SHARE']] if env.get('RUNTIME_TEST_PG_SHARE') else []
        with (output.parent / 'control-plane-run.log').open('x') as log:
            run('initdb', '-D', data, '-A', 'trust', '--no-locale', '-E', 'UTF8', *shared, stdout=log, stderr=subprocess.STDOUT, check=True)
            run('pg_ctl', '-D', data, '-l', work/'postgres.log', '-o', f"-k {work} -h '' -c max_connections=160 -c shared_buffers=32MB", '-w', 'start', stdout=log, stderr=subprocess.STDOUT, check=True)
            try:
                run('bash', 'scripts/migrate.sh', 'apply', 'capacity-fixture', stdout=log, stderr=subprocess.STDOUT, check=True)
                result = run('go', 'test', '-count=1', '-tags', 'integration', './internal/controlplane', '-run', '^TestControlPlanePerformance$', '-v', '-timeout', '180s', timeout=210, stdout=log, stderr=subprocess.STDOUT)
            finally:
                stopped = run('pg_ctl', '-D', data, '-m', 'fast', '-w', 'stop', stdout=log, stderr=subprocess.STDOUT)
                if stopped.returncode:
                    raise RuntimeError('private PostgreSQL cleanup failed')
    if not output.exists():
        print((output.parent/'control-plane-run.log').read_text()[-6000:])
        return 1
    report = json.loads(output.read_text())
    cpu = next((line.split(':',1)[1].strip() for line in Path('/proc/cpuinfo').read_text().splitlines() if line.startswith('model name')), platform.machine())
    memory_bytes = int(Path('/proc/meminfo').read_text().splitlines()[0].split()[1]) * 1024
    report.update(host={'cpu_model':cpu, 'memory_bytes':memory_bytes, 'kernel':platform.release(), 'architecture':platform.machine(), 'logical_cpus':os.cpu_count(), 'postgres':subprocess.check_output(['psql','--version'],env=env,text=True).strip(), 'cache_policy':'new private database cluster; cold phase retained; subsequent phases warmed'}, source_dirty=bool(dirty), runner_cleanup={'postgres_stopped': True, 'temporary_cluster_removed': not work.exists()},
                  completed_at=datetime.datetime.now(datetime.timezone.utc).isoformat())
    output.write_text(json.dumps(report, indent=2)+'\n')
    print(json.dumps({k: report[k] for k in ('status', 'source_commit', 'source_dirty', 'summary', 'drain_seconds', 'completed_jobs', 'runner_cleanup')}, indent=2))
    return int(result.returncode != 0 or report['status'] != 'PASSED')

if __name__ == '__main__':
    raise SystemExit(main())
