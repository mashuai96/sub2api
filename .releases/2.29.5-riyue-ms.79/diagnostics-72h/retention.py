"""Keep only the last 72 hours of Sub request diagnostics, in small transactions."""
import datetime as dt
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys
import time
import urllib.request

TABLES = {'request_connection_traces': 'started_at', 'request_timing_details': 'created_at'}
STATE = Path('/var/lib/subms-diagnostics-72h')
CFG = Path(__file__).resolve().parent / 'identity.json'
ROLE = 'riyue_detail_retention'
LIMIT = 2000


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def stamp(value):
    parsed = dt.datetime.fromisoformat(value)
    require(parsed.tzinfo is not None, 'timezone missing')
    return "'" + parsed.astimezone(dt.timezone.utc).isoformat() + "'::timestamptz"


def sql(table, oid, cutoff, cursor=None, limit=LIMIT):
    column = TABLES[table]
    require(type(oid) is int and oid > 0 and type(limit) is int and 1 <= limit <= LIMIT, 'invalid batch')
    rel = 'public.' + table
    edge = stamp(cutoff)
    lower = ' AND '+column+' >= '+stamp(cursor) if cursor else ''
    return f"""
BEGIN;
LOCK TABLE ONLY {rel} IN ROW EXCLUSIVE MODE;
DO $$ BEGIN
 IF current_user <> '{ROLE}' OR {edge} > transaction_timestamp()-interval '72 hours'
 OR '{rel}'::regclass::oid <> {oid}
 OR NOT EXISTS (SELECT 1 FROM pg_class WHERE oid={oid} AND relkind='r' AND NOT relrowsecurity AND NOT relispartition)
 OR NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid={oid} AND attname='{column}' AND atttypid='timestamptz'::regtype AND attnotnull AND NOT attisdropped)
 OR EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid={oid})
 OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND (conrelid={oid} OR confrelid={oid}))
 OR EXISTS (SELECT 1 FROM pg_inherits WHERE inhrelid={oid} OR inhparent={oid})
 OR EXISTS (SELECT 1 FROM pg_rewrite WHERE ev_class={oid})
 THEN RAISE EXCEPTION 'unexpected retention scope'; END IF;
END $$;
WITH victims AS MATERIALIZED (
 SELECT ctid FROM ONLY {rel} WHERE {column} < {edge}{lower} ORDER BY {column} LIMIT {limit}
), removed AS (
 DELETE FROM ONLY {rel} WHERE ctid=ANY(ARRAY(SELECT ctid FROM victims))
 AND {column} < {edge} AND {column} < transaction_timestamp()-interval '72 hours'
 RETURNING {column}
)
SELECT json_build_object('rows',count(*),'oldest',min({column}),'newest',max({column})) FROM removed;
COMMIT;
"""


class Database:
    def __init__(self):
        self.proc = sp.Popen(['/usr/bin/docker','exec','-i','subms-postgres-local',
                              'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','sub2api','-d','sub2api'],
                             stdin=sp.PIPE, stdout=sp.PIPE, text=True)

    def ask(self, text):
        self.proc.stdin.write(text + "\n\\echo ok\n")
        self.proc.stdin.flush()
        lines = []
        while True:
            line = self.proc.stdout.readline()
            require(line, 'psql session ended')
            if line.strip() == 'ok':
                return json.loads(''.join(lines))
            lines.append(line)

    def close(self):
        self.proc.stdin.close()
        self.proc.wait(timeout=10)


def healthy():
    if os.getloadavg()[0] > (os.cpu_count() or 1) or shutil.disk_usage('/var/lib').free < 50 * 2**30:
        return False
    if int(re.search(r'MemAvailable:\s+(\d+)',Path('/proc/meminfo').read_text())[1]) < 2 * 2**20:
        return False
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    for port in (9009,9010):
        try:
            with opener.open(f'http://127.0.0.1:{port}/readyz',timeout=3) as response:
                if response.status != 200:
                    return False
        except OSError:
            return False
    return True


def write(receipt):
    receipt['updated'] = dt.datetime.now(dt.timezone.utc).isoformat()
    tmp = STATE / 'last.tmp'
    tmp.write_text(json.dumps(receipt, sort_keys=True)+'\n')
    tmp.replace(STATE / 'last.json')


def start(db, identity):
    actual = db.ask("""
SET application_name='subms_diagnostics_72h';
SET search_path=pg_catalog;
SET statement_timeout='4s';
SET lock_timeout='250ms';
SET idle_in_transaction_session_timeout='5s';
SET max_parallel_workers_per_gather=0;
SET timezone='UTC';
SELECT json_build_object('system',system_identifier::text,'database',(SELECT oid::int FROM pg_database
 WHERE datname=current_database()),'relations',json_build_object(
 'request_connection_traces','public.request_connection_traces'::regclass::oid::int,
 'request_timing_details','public.request_timing_details'::regclass::oid::int))
FROM pg_control_system() WHERE NOT pg_is_in_recovery() AND current_database()='sub2api';
""")
    require(actual == identity and set(identity['relations']) == set(TABLES), 'unexpected DB or relation identity')
    require(db.ask(f"""
SET ROLE {ROLE};
SELECT json_build_object('allowed',current_user='{ROLE}' AND NOT rolsuper AND NOT rolcanlogin
  AND NOT has_table_privilege('public.usage_logs','DELETE') AND NOT has_table_privilege('public.usage_billing_events','DELETE')
  AND has_table_privilege('public.request_connection_traces','DELETE')
  AND has_table_privilege('public.request_timing_details','DELETE'),
  'locked',pg_try_advisory_lock(724821, 72)) FROM pg_roles WHERE rolname=current_user;
""") == {'allowed': True, 'locked': True}, 'unexpected privileges or lock held')
    return db.ask("SELECT to_json(transaction_timestamp()-interval '72 hours');")


def execute(db, report, action):
    identity = json.loads(CFG.read_text())
    cutoff = start(db,identity)
    report.update(cutoff=cutoff, status='running')
    stats = report['tables']
    deadline = time.monotonic() + 1500
    pending = list(TABLES)
    for table in pending:
        stats[table] = dict(rows=0,batches=0,newest=None,oldest=None)
    if action == 'check':
        for table,column in TABLES.items():
            query = sql(table,identity['relations'][table],cutoff)
            query = query.replace('WITH victims', 'EXPLAIN (FORMAT JSON) WITH victims').replace('COMMIT;', 'ROLLBACK;')
            plan = db.ask(query)
            require('Tid Scan' in str(plan) and 'Index Scan' in str(plan) and 'Seq Scan' not in str(plan), 'plan changed')
            stats[table]['first'] = db.ask(f"SELECT to_json(min({column})) FROM ONLY public.{table};")
        report['status']='checked'
        return
    write(report)
    i = 0
    while pending:
        if i % 20 == 0:
            write(report)
            if time.monotonic() >= deadline or not healthy():
                report['status']='deferred'
                return
        table = pending.pop(0)
        item = stats[table]
        result = db.ask(sql(table,identity['relations'][table],cutoff,item['newest']))
        require(0 <= result['rows'] <= LIMIT, 'batch overflow')
        if result['rows']:
            require(dt.datetime.fromisoformat(result['newest']) < dt.datetime.fromisoformat(cutoff), 'cutoff error')
            item['oldest'] = item['oldest'] or result['oldest']
            item['newest'] = result['newest']
            item['rows'] += result['rows']
            item['batches'] += 1
            pending.append(table)
            time.sleep(0.055)
        else:
            col = TABLES[table]
            remaining = db.ask(f"SELECT to_json(EXISTS(SELECT 1 FROM ONLY public.{table} WHERE {col} < {stamp(cutoff)}));")
            if remaining:
                item['newest'] = None
                pending.append(table)
            else:
                item['expired_remaining'] = 0
        i += 1
    report['status']='complete'


def main():
    import fcntl
    os.umask(0o077)
    require(sys.argv[1:] in (['check'],['apply']), 'use check or apply')
    require(STATE.is_dir() and STATE.resolve()==STATE and STATE.stat().st_uid==0, 'unexpected state path')
    with (STATE/'run.lock').open('a') as lock:
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        report = dict(started=dt.datetime.now(dt.timezone.utc).isoformat(),hours=72,tables={})
        db = Database()
        try:
            execute(db,report,sys.argv[1])
        except Exception:
            report['status']='failed'
            raise
        finally:
            db.close()
            if sys.argv[1]=='apply':
                write(report)
            print(json.dumps(report),flush=True)


if __name__ == '__main__':
    main()
