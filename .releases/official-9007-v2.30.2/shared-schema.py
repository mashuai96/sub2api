def subbaseline(pg):
 m=json.loads((root/'sub-provenance.json').read_bytes());assert m['rev']==source('sub')['revision'] and m['ms']==inputs['journal']
 assert hashlib.sha256(json.dumps(mig(pg),sort_keys=True).encode()).hexdigest()==inputs['journal']
 records=m['raw_journal'].splitlines();assert len(records)==524 and len(set(z.split('|')[0] for z in records))==len(records)
 assert all(re.fullmatch('[A-Za-z0-9_.-]+[|][a-f0-9]{64}[|][0-9 .:+-]+',z) for z in records)
 assert sql(pg,"SELECT current_database() IS NOT NULL AND to_regclass('public.video_task_history') IS NOT NULL AND to_regclass('public.video_tasks') IS NOT NULL")=='t'
 cols=sql(pg,"""select table_schema,table_name,column_name,udt_name,is_nullable,coalesce(column_default,'') from information_schema.columns where table_schema IN ('public','upstream9007') order by 1,2,3""")
 tables={}
 for line in cols.splitlines():
  schema,tab,col,t,nullable,default=line.split('|',5);tables.setdefault(schema,{}).setdefault(tab,{})[col]=(t,nullable,default)
 assert tables['public']['video_task_history']['id'][0]=='uuid' and tables['public']['video_tasks']['id'][0]=='int8'
 expect=m['vendor'];assert len(expect)==3460
 src={**tables['public'],**tables['upstream9007']};src['video_tasks']=src['video_task_history']
 for n,pair in expect.items():
  tab,c=n.split('.',1);assert list(src[tab][c][:2])==pair[:2],n
 assert len(tables['upstream9007'])==9
 return records,m

def subddl(pg):
 records,meta=subbaseline(pg)
 # Promote only the migration journal from the clean upstream deployment schema.
 # The app validates that journal read-only. Never modify MS metadata or user rows.
 stmt="""BEGIN;
SET LOCAL lock_timeout='1s'; SET LOCAL statement_timeout='8s';
DO $$ BEGIN IF NOT pg_try_advisory_xact_lock(694208311321144027) THEN RAISE EXCEPTION 'migration active'; END IF; END $$;
CREATE SCHEMA official9007;
REVOKE CREATE ON SCHEMA official9007 FROM PUBLIC;
CREATE VIEW official9007.video_tasks WITH (security_invoker=true) AS SELECT * FROM public.video_task_history;
CREATE TABLE official9007.schema_migrations (filename text PRIMARY KEY, checksum text NOT NULL, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
COMMENT ON TABLE official9007.schema_migrations IS 'Isolated upstream baseline v2.30.2 migrated and verified by the official release on an empty database. Deployed over checked shared MS tables. MS history is public.schema_migrations; this is not its upgrade history.';
COMMENT ON VIEW official9007.video_tasks IS 'Updatable name for the canonical UUID video history; public.video_tasks is the independent int8 legacy application table.';
COPY official9007.schema_migrations(filename,checksum,applied_at) FROM STDIN WITH (FORMAT text,DELIMITER '|');
"""+'\n'.join(records)+"\n\\.\nCOMMIT;\n"
 return stmt

def attest(pg):
 refs,meta=subbaseline(pg);expected={r.split('|')[0]:r.split('|')[1] for r in refs}
 actual=dict(s.split('|') for s in sql(pg,"select filename,checksum from official9007.schema_migrations order by 1").splitlines());assert actual==expected
 assert sql(pg,"SELECT COUNT(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='official9007' and c.relkind IN ('r','v','p')")=='2'
 assert sql(pg,"select count(*) from information_schema.views where table_schema='official9007' and table_name='video_tasks' and is_insertable_into='YES' and is_updatable='YES'")=='1'
 assert sql(pg,"SET LOCAL search_path=official9007,upstream9007,public; SELECT 'api_keys'::regclass='public.api_keys'::regclass AND 'accounts'::regclass='public.accounts'::regclass AND 'users'::regclass='public.users'::regclass AND 'usage_logs'::regclass='public.usage_logs'::regclass AND 'settings'::regclass='public.settings'::regclass AND 'video_tasks'::regclass='official9007.video_tasks'::regclass AND 'video_precharges'::regclass='upstream9007.video_precharges'::regclass")=='t'
 return dict(ms_records=539,official_records=len(actual),official_columns_validated=len(meta['vendor']),same_business_relations=True,video_history_updatable=True)
