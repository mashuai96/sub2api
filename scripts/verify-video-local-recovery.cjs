// Full local database restore and old/new binary compatibility. Dumps may contain
// imported credentials; filenames inherited from synthetic runs do not sanitize them.
const fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
const assert=require('node:assert/strict');
const {execFileSync}=require('node:child_process');
const root=path.resolve(__dirname,'..'),dir=path.join(root,'.build/video-local');
const docker=(...args)=>execFileSync('docker',args,{encoding:'utf8',maxBuffer:32<<20});
const wait=ms=>new Promise(r=>setTimeout(r,ms));
const context=docker('context','show').trim();
assert.match(JSON.parse(docker('context','inspect',context))[0].Endpoints.docker.Host,/^(unix|npipe):\/\//);
const app=JSON.parse(docker('inspect','sub-ms-video-local-app'))[0];
assert.equal(app.Config.Labels['com.docker.compose.project'],'sub-ms-video-local');
const env=Object.fromEntries(app.Config.Env.map(l=>{const i=l.indexOf('=');return [l.slice(0,i),l.slice(i+1)]}));
const stamp=Date.now().toString(36),database='sub_ms_video_rollback_'+stamp;
const sql=(db,q)=>docker('exec','sub-ms-video-local-postgres','psql','-X','-v','ON_ERROR_STOP=1','-U','sub_ms_local','-d',db,'-tAc',q).trim();
const snapshot=db=>sql(db,`SELECT json_build_object('users',(SELECT count(*) FROM users),'balance',(SELECT sum(balance) FROM users),'frozen',(SELECT sum(frozen_balance) FROM users),'usage',(SELECT count(*) FROM usage_logs),'charges',(SELECT sum(actual_cost) FROM usage_logs),'tasks',(SELECT count(*) FROM video_tasks),'completed',(SELECT count(*) FROM video_tasks WHERE status='succeeded'),'migrations',(SELECT count(*) FROM schema_migrations))`);
const report={stamp,source:'sub_ms_video_local',database,versions:[],passed:false};
const names=[];
async function call(name,p,token,body){
 const args=['exec',name,'curl','-sS','--max-time','10','-w','\n%{http_code}','http://127.0.0.1:8080'+p];
 if(token)args.push('-H','Authorization: Bearer '+token);
 if(body)args.push('-H','Content-Type: application/json','--data',JSON.stringify(body));
 const raw=docker(...args),idx=raw.lastIndexOf('\n'),code=Number(raw.slice(idx+1));assert.equal(code,200,p+': '+raw.slice(0,300));return JSON.parse(raw.slice(0,idx));
}
(async()=>{
 assert.equal(sql('sub_ms_video_local',"SELECT count(*) FROM video_tasks WHERE status IN ('queued','processing') OR settlement IS NOT NULL OR (status='failed' AND upstream_video_url IS NOT NULL)"),'0','finish local pending jobs before rollback rehearsal');
 const dump=execFileSync('docker',['exec','sub-ms-video-local-postgres','pg_dump','-U','sub_ms_local','-d','sub_ms_video_local','-Fc'],{maxBuffer:128<<20});
 const filename=path.join(dir,'full-synthetic-'+stamp+'.dump');fs.writeFileSync(filename,dump);report.backup={file:path.basename(filename),bytes:dump.length,sha256:crypto.createHash('sha256').update(dump).digest('hex')};
 docker('exec','sub-ms-video-local-postgres','createdb','-U','sub_ms_local',database);
 execFileSync('docker',['exec','-i','sub-ms-video-local-postgres','pg_restore','--exit-on-error','--no-owner','-U','sub_ms_local','-d',database],{input:dump,maxBuffer:8<<20});
 const before=snapshot(database);assert.equal(before,snapshot('sub_ms_video_local'));report.before=JSON.parse(before);
 const redis='sub-ms-video-local-rollback-redis-'+stamp;names.push(redis);docker('run','-d','--rm','--name',redis,'--network','sub-ms-video-local-isolated','redis:7-alpine');
 for(const [label,image] of [['previous','local/sub-ms:video-batches-20261109-r1'],['current','local/sub-ms:video-reference-20261109-r2']]){
  const name='sub-ms-video-local-rollback-'+label+'-'+stamp;names.push(name);
  const runEnv={...env,DATABASE_DBNAME:database,REDIS_HOST:redis,REDIS_DB:'0',IMAGE_STORAGE_ENABLED:'false',AUTO_SETUP:'true'};
  const args=['run','-d','--rm','--name',name,'--network','sub-ms-video-local-isolated','--init','--memory','1536m'];
  for(const [key,value] of Object.entries(runEnv))args.push('-e',key+'='+value);
  args.push(image);docker(...args);
  let healthy=false;for(let i=0;i<90;i++){try{await call(name,'/health');healthy=true;break}catch{}await wait(1000)}assert(healthy,label+' failed to start');
  const version=docker('exec',name,'/app/sub2api','-version').trim();
  const auth=await call(name,'/api/v1/auth/login','',{email:env.ADMIN_EMAIL,password:env.ADMIN_PASSWORD});const token=auth.data.access_token;assert(token);
  await call(name,'/api/v1/admin/users?page=1&page_size=10',token);
  await call(name,'/api/v1/admin/groups?page=1&page_size=10',token);
  await call(name,'/api/v1/admin/usage?page=1&page_size=10',token);
  if(label==='current'){const tasks=await call(name,'/api/v1/admin/video-tasks?limit=100',token);assert(tasks.data.total>0)}
  assert.equal(snapshot(database),before,label+' changed accounting data');
  report.versions.push({label,image,version,imageID:JSON.parse(docker('inspect',name))[0].Image,healthy:true,accountingUnchanged:true});
  docker('stop','--time','30',name);names.splice(names.indexOf(name),1);
 }
 assert.equal(snapshot('sub_ms_video_local'),before,'live synthetic data changed during clone rehearsal');
 report.passed=true;console.log(JSON.stringify({passed:true,versions:report.versions,backup:report.backup}));
})().catch(e=>{report.error=e.stack;console.error(e.stack);process.exitCode=1}).finally(()=>{
 for(const name of names.reverse()){try{docker('stop','--time','30',name)}catch{}}
 fs.writeFileSync(path.join(dir,'rollback-'+stamp+'.json'),JSON.stringify(report,null,2));
});
