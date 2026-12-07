// Synthetic acceptance only: refuses non-local Docker and fixed non-local URLs.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const http = require('node:http');
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const root = path.resolve(__dirname, '..');
const sandboxFile = process.env.VIDEO_SANDBOX_STATE;
const sandbox = sandboxFile ? JSON.parse(fs.readFileSync(sandboxFile, 'utf8')) : null;
if (sandbox) assert.match(sandbox.project, /^sub-ms-release-check-[a-z0-9]+$/);
const project = sandbox?.project ?? 'sub-ms-video-local';
const dir = sandboxFile ? path.dirname(path.resolve(sandboxFile)) : path.join(root, '.build/video-local');
const env = Object.fromEntries(fs.readFileSync(path.join(dir, 'local.env'), 'utf8').trim().split(/\r?\n/).map(l => {const i=l.indexOf('=');return [l.slice(0,i),l.slice(i+1)]}));
const base = sandbox?.base ?? 'http://127.0.0.1:19090', fixture = sandbox?.fixture ?? 'http://127.0.0.1:19093';
for (const address of [base, fixture]) assert.equal(new URL(address).hostname, '127.0.0.1');
const origin = sandbox?.origin ?? 'http://203.0.113.4:8081';
const isolated = sandbox?.network ?? 'sub-ms-video-local-isolated';
const container = name => `${project}-${name}`;
const database = sandbox?.database ?? 'sub_ms_video_local';
const runID = Date.now().toString(36), evidence = [];
const docker = (...args) => execFileSync('docker', args, {encoding:'utf8',maxBuffer:16<<20});
const context = docker('context','show').trim();
assert.match(JSON.parse(docker('context','inspect',context))[0].Endpoints.docker.Host,/^(npipe|unix):\/\//);
assert.equal(JSON.parse(docker('inspect',container('app')))[0].Config.Labels['com.docker.compose.project'],project);
const sql = query => docker('exec','-i',container('postgres'),'psql','-X','-v','ON_ERROR_STOP=1','-U','sub_ms_local','-d',database,'-tAc',query).trim();
const quote = v => "'" + String(v).replaceAll("'","''") + "'";
const delay = ms => new Promise(resolve=>setTimeout(resolve,ms));
let adminToken, userToken, user, observerToken;
async function request(p, {token=adminToken,method='GET',body,headers={},origin=base,expected=200}={}) {
  assert([base,fixture].includes(origin));
  const r = await fetch(origin+p,{method,headers:{...(token?{Authorization:'Bearer '+token}:{}),...(body!==undefined?{'Content-Type':'application/json'}:{}),...headers},body:body===undefined?undefined:JSON.stringify(body),signal:AbortSignal.timeout(45000),redirect:'manual'});
  const raw=await r.text(); let data;try{data=JSON.parse(raw)}catch{data=raw}
  if(expected!==null) assert([expected].flat().includes(r.status),`${method} ${p}: expected ${expected}, got ${r.status}: ${raw.slice(0,700)}`);
  return {status:r.status,data:data?.data??data,raw,headers:r.headers};
}
async function step(name, fn) {
  const start=performance.now();
  try {const detail=await fn();evidence.push({name,pass:true,ms:Math.round(performance.now()-start),detail});console.log('PASS',name)}
  catch(e){evidence.push({name,pass:false,error:e.message});throw e}
  finally {fs.writeFileSync(path.join(dir,'acceptance-'+runID+'.json'),JSON.stringify(evidence,null,2))}
}
async function login(email,password){const r=await request('/api/v1/auth/login',{token:'',method:'POST',body:{email,password}});assert(r.data.access_token);return r.data}
const stats=async()=> (await request('/control/stats',{origin:fixture,token:''})).data;
async function waitTask(key,id,predicate,limit=120000){const end=Date.now()+limit;let last;do{last=(await request('/v1/videos/tasks/'+id,{token:key})).data;if(predicate(last))return last;await delay(700)}while(Date.now()<end);throw new Error('Task timed out '+id+': '+JSON.stringify(last))}
async function taskRow(id){return JSON.parse(sql(`SELECT row_to_json(t) FROM (SELECT task_id,status,work_phase,work_error,hold_amount,actual_cost,provider_task_id,retry_count,storage_key,settlement IS NOT NULL AS has_settlement FROM video_tasks WHERE task_id=${quote(id)}) t`))}
async function action(id,action,more={}){return request('/api/v1/admin/video-tasks/'+id+'/actions',{method:'POST',body:{action,reason:'Synthetic local acceptance '+runID,...more}})}
async function makeChannel(protocol,model,{prices=true,zero=false,credentials={},rules=[]}={}){
  const platform=protocol==='grok_video'?'grok':'openai';
  const group=(await request('/api/v1/admin/groups',{method:'POST',body:{name:'Local '+protocol+' '+runID+' '+crypto.randomBytes(2).toString('hex'),platform,rate_multiplier:1,subscription_type:'standard',video_pricing_mode:'per_second',video_max_inflight_per_user:30,...(prices?{video_price_720p:zero?0:0.1,video_price_1080p:zero?0:0.1}:{}),video_price_rules:rules}})).data;
  const account=(await request('/api/v1/admin/accounts',{method:'POST',body:{name:'Synthetic '+protocol+' '+runID,platform,type:'apikey',credentials:{api_key:'sk-synthetic-not-real',base_url:origin,video_protocol:protocol,...credentials},extra:{video_concurrency:30},concurrency:30,priority:1000,group_ids:[group.id],rate_multiplier:1}})).data;
  const key=(await request('/api/v1/keys',{token:userToken,method:'POST',body:{name:'Synthetic '+protocol+' '+runID,group_id:group.id}})).data;
  assert(key.key);return {group,account,key:key.key,keyID:key.id,model,protocol};
}
async function submit(c,scenario='normal',fields={},idem){return (await request('/v1/videos/tasks',{token:c.key,method:'POST',body:{model:c.model,prompt:'scenario:'+scenario,duration:c.protocol==='minimax_video'?6:5,resolution:c.protocol==='minimax_video'?'1080p':'720p',...fields},headers:idem?{'Idempotency-Key':idem}:{},expected:202})).data}
async function download(url){
  const u=new URL(url);assert.equal(u.hostname,'storage.localhost');assert.equal(u.port,'19092');
  return new Promise((resolve,reject)=>{http.get({hostname:'127.0.0.1',port:sandbox?.storagePort ?? 19092,path:u.pathname+u.search,headers:{Host:u.host}},r=>{const parts=[];r.on('data',b=>parts.push(b));r.on('end',()=>{try{assert.equal(r.statusCode,200);const b=Buffer.concat(parts);assert.equal(b.subarray(4,8).toString(),'ftyp');assert(b.length>1<<20);resolve({bytes:b.length})}catch(e){reject(e)}})}).on('error',reject)})
}
(async()=>{
 await step('health and isolated network',async()=>{
   let ready=false;
   for(let i=0;i<60;i++){try{await request('/health',{token:''});ready=true;break}catch{await delay(1000)}}
   assert(ready,'local application did not become healthy within startup grace');
   const net=JSON.parse(docker('network','inspect',isolated))[0];assert.equal(net.Internal,true);
   const containers=Object.values(net.Containers);assert.equal(containers.length,6);
   for(const name of ['app','fixture','postgres','redis','storage'])assert.deepEqual(Object.keys(JSON.parse(docker('inspect',container(name)))[0].NetworkSettings.Networks),[isolated]);
   return {containers:containers.length,applicationExternalNetwork:false};
 });
 await step('synthetic authentication fixtures',async()=>{
   const auth=await login('admin@sub-ms.local',env.LOCAL_ADMIN_PASSWORD);adminToken=auth.access_token;
   const admin=auth.user??(await request('/api/v1/auth/me')).data;
   // Test fixture, not a real legal acknowledgement or acceptance endpoint call.
   const value=JSON.stringify({version:'v2026.06.10',admin_user_id:admin.id,provenance:'synthetic local fixture; no legal acknowledgement',accepted_at:'1970-01-01T00:00:00Z'});
   sql(`INSERT INTO settings(key,value) VALUES(${quote('admin_compliance_acknowledgement:'+admin.id)},${quote(value)}) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`);
   const password=crypto.randomBytes(24).toString('hex');
   user=(await request('/api/v1/admin/users',{method:'POST',body:{email:`video-${runID}@example.invalid`,password,username:'Synthetic Video',balance:500,concurrency:100}})).data;
   userToken=(await login(user.email,password)).access_token;
   const observer=(await request('/api/v1/admin/users',{method:'POST',body:{email:`observer-${runID}@example.invalid`,password,role:'observer',balance:0,concurrency:1}})).data;
   observerToken=(await login(observer.email,password)).access_token;
   fs.writeFileSync(path.join(dir,'browser-session.json'),JSON.stringify({adminToken,admin,userToken,user,base}),{mode:0o600});
   return {admin:admin.id,user:user.id,observer:observer.id};
 });
 const jsonConfig={submit_path:'/jobs',query_path:'/jobs/{id}',task_id_path:'id',status_path:'status',url_path:'url',duration_path:'duration',resolution_path:'resolution'};
 let channels;
 await step('create six isolated provider configurations',async()=>{
   channels=[];
   for(const [protocol,model] of [['json_video','synthetic-json'],['openai_video','synthetic-openai-video'],['seedance_ark','synthetic-seedance'],['wan_video','wan2.7-t2v'],['minimax_video','MiniMax-Hailuo-2.3'],['grok_video','grok-imagine-video']]){
     channels.push(await makeChannel(protocol,model,{credentials:protocol==='json_video'?{video_protocol_config:jsonConfig}:{}}));
   }
   fs.writeFileSync(path.join(dir,'channels.json'),JSON.stringify(channels),{mode:0o600});
   return channels.map(c=>({protocol:c.protocol,group:c.group.id,account:c.account.id}));
 });
 const c=channels[0];
 let completed;
 await step('provider completion storage download and one debit',async()=>{
   const tasks=[];for(const ch of channels) tasks.push({ch,task:await submit(ch)});
   const result=[];
   for(const {ch,task} of tasks){const final=await waitTask(ch.key,task.id,v=>v.status==='completed');assert(final.video?.url);const file=await download(final.video.url);const rows=JSON.parse(sql(`SELECT json_build_object('n',count(*),'cost',sum(actual_cost)) FROM usage_logs WHERE request_id=${quote('grok-video:'+task.id)}`));assert.equal(rows.n,1);assert(Math.abs(rows.cost-(ch.protocol==='minimax_video'?0.6:0.5))<1e-8);result.push({protocol:ch.protocol,task:task.id,cost:rows.cost,...file});if(ch===c)completed=task.id}
   return result;
 });
 await step('authorization and safe admin diagnostics',async()=>{
   for(const token of ['',userToken,observerToken,c.key]) await request('/api/v1/admin/video-tasks',{token,expected:[401,403]});
   await request('/v1/videos/tasks/'+completed,{token:channels[1].key,expected:404});
   const list=(await request('/api/v1/admin/video-tasks?limit=100')).data;assert(list.items.length>=6);
   for(const row of list.items){assert(!row.video);for(const k of ['request_payload','credentials','raw_response','upstream_video_url'])assert(!(k in row))}
   await request('/api/v1/admin/video-tasks/'+completed+'/actions',{token:userToken,method:'POST',body:{action:'retry',reason:'synthetic denied action'},expected:403});
   const scoped=(await request('/api/v1/admin/settings/admin-api-keys',{method:'POST',body:{name:'Synthetic restricted '+runID,enabled:true,policy:{rules:[],global_permissions:[]}}})).data;
   assert(scoped.key);
   await request('/api/v1/admin/video-tasks',{token:'',headers:{'x-api-key':scoped.key},expected:403});
   await request('/api/v1/admin/video-tasks/'+completed+'/actions',{token:'',headers:{'x-api-key':scoped.key},method:'POST',body:{action:'retry',reason:'synthetic denied scoped action'},expected:403});
 });
 await step('unknown fields and unpriced requests never submit',async()=>{
   const unpriced=await makeChannel('json_video','synthetic-unpriced',{prices:false,credentials:{video_protocol_config:jsonConfig}});
   const before=(await stats()).submissions;
   await request('/v1/videos/tasks',{token:c.key,method:'POST',body:{model:c.model,prompt:'synthetic',duration:5,resolution:'720p',unsupported_flag:true},expected:400});
   await request('/v1/videos/tasks',{token:unpriced.key,method:'POST',body:{model:unpriced.model,prompt:'synthetic',duration:5,resolution:'720p'},expected:400});
   assert.equal((await stats()).submissions,before);
 });
 await step('zero price and audio-independent reference multiplier',async()=>{
   const zero=await makeChannel('json_video','synthetic-zero',{zero:true,credentials:{video_protocol_config:jsonConfig}});
   const priced=await makeChannel('json_video','synthetic-reference',{credentials:{video_protocol_config:jsonConfig},rules:[{model:'*',mode:'per_second',resolution:'720p',unit_price:0.1,has_reference_video:true,price_multiplier:1.5}]});
   const cases=[[zero,await submit(zero),0]];
   for(const generate_audio of [undefined,false,true])cases.push([priced,await submit(priced,'normal',{reference_videos:[origin+'/reference.mp4'],...(generate_audio===undefined?{}:{generate_audio})}),0.75]);
   cases.push([priced,await submit(priced),0.5]);
   for(const [ch,t,cost] of cases){await waitTask(ch.key,t.id,v=>v.status==='completed');const row=await taskRow(t.id);assert(Math.abs(row.actual_cost-cost)<1e-8)}
   for(const unit_price of [undefined,null])await request('/api/v1/admin/groups',{method:'POST',body:{name:'Invalid synthetic rule '+runID,platform:'openai',rate_multiplier:1,video_price_rules:[{mode:'per_second',unit_price}]},expected:400});
   for(const unit_price of [undefined,null])await request('/api/v1/admin/groups/'+priced.group.id,{method:'PUT',body:{video_price_rules:[{mode:'per_second',unit_price}]},expected:400});
 });
 await step('concurrent idempotency and conflict',async()=>{
   // Let the periodic redacted snapshot replace initial full-account cache state.
   await delay(65000);
   const before=(await stats()).submissions;
   const responses=await Promise.all(Array.from({length:8},()=>submit(c,'normal',{},'same-'+runID)));
   assert.equal(new Set(responses.map(r=>r.id)).size,1);assert.equal((await stats()).submissions,before+1);
   await request('/v1/videos/tasks',{token:c.key,method:'POST',headers:{'Idempotency-Key':'same-'+runID},body:{model:c.model,prompt:'different',duration:5,resolution:'720p'},expected:409});
   await waitTask(c.key,responses[0].id,v=>v.status==='completed');
   assert.equal(Number(sql(`SELECT count(*) FROM usage_logs WHERE request_id=${quote('grok-video:'+responses[0].id)}`)),1);
 });
 await step('generation failure refunds hold',async()=>{
   const t=await submit(c,'failed');await waitTask(c.key,t.id,v=>v.status==='failed');
   assert.equal(Number(sql(`SELECT count(*) FROM usage_logs WHERE request_id=${quote('grok-video:'+t.id)}`)),0);
   assert.equal(sql(`SELECT hold_id IS NULL FROM video_tasks WHERE task_id=${quote(t.id)}`),'t');
 });
 await step('storage outage is nonterminal and retries without resubmit',async()=>{
   const before=(await stats()).submissions,t=await submit(c,'storage_retry');
   const retry=await waitTask(c.key,t.id,v=>v.stage==='storage_retry');assert.equal(retry.status,'in_progress');assert.equal(retry.retryable,true);
   await waitTask(c.key,t.id,v=>v.status==='completed');assert.equal((await stats()).submissions,before+1);
 });
 await step('unknown submit requires reconciliation without resubmit',async()=>{
   const before=(await stats()).submissions,t=await submit(c,'unknown');
   const unknown=await waitTask(c.key,t.id,v=>v.requires_review);assert.equal(unknown.status,'in_progress');
   const jobs=Object.values((await stats()).jobs);const provider=jobs.find(j=>j.ID==='fixture-'+(before+1));assert(provider);
   await action(t.id,'attach_provider_task',{provider_task_id:provider.ID});
   await waitTask(c.key,t.id,v=>v.status==='completed');assert.equal((await stats()).submissions,before+1);
   const history=(await request('/api/v1/admin/video-tasks/'+t.id+'/actions')).data;assert.equal(history.length,1);
 });
 await step('unexpected upstream cost requires review without download/debit',async()=>{
   const before=(await stats()).submissions,t=await submit(c,'overduration');
   await waitTask(c.key,t.id,v=>v.requires_review);assert.equal((await taskRow(t.id)).work_error,'VIDEO_HOLD_EXCEEDED');
   const j=(await stats()).jobs['fixture-'+(before+1)];assert.equal(j.Downloads,0);
   assert.equal(Number(sql(`SELECT count(*) FROM usage_logs WHERE request_id=${quote('grok-video:'+t.id)}`)),0);
   await action(t.id,'resolve_without_charge');await waitTask(c.key,t.id,v=>v.status==='failed');
 });
 await step('read-only polling load and application restart',async()=>{
   const t=await submit(c,'long');const row=await taskRow(t.id);
   const starts=performance.now();await Promise.all(Array.from({length:30},()=>request('/v1/videos/tasks/'+t.id,{token:c.key})));const ms=Math.round(performance.now()-starts);
   const oldID=docker('inspect','--format','{{.Id}}',container('app')).trim();
   docker('restart','--time','30',container('app'));
   let healthy=false;for(let i=0;i<60;i++){try{await request('/health',{token:''});healthy=true;break}catch{}await delay(1000)}assert(healthy);
   assert.equal(docker('inspect','--format','{{.Id}}',container('app')).trim(),oldID);
   await request('/control/release?task_id='+row.provider_task_id,{origin:fixture,token:'',method:'POST'});
   await waitTask(c.key,t.id,v=>v.status==='completed');assert.equal(Number(sql(`SELECT count(*) FROM usage_logs WHERE request_id=${quote('grok-video:'+t.id)}`)),1);
   return {readRequests:30,totalMs:ms};
 });
 await step('text Responses and Chat routes including Fast billing',async()=>{
   const textChannel=await makeChannel('json_video','gpt-4.1',{credentials:{video_protocol_config:jsonConfig,api_protocol:'responses'}});
   for(const endpoint of ['/v1/responses','/v1/chat/completions']){
     for(const stream of [false,true]){
       const input=endpoint.endsWith('responses')?{input:'synthetic local test'}:{messages:[{role:'user',content:'synthetic local test'}]};
       const r=await request(endpoint,{token:textChannel.key,method:'POST',body:{model:'gpt-4.1',stream,service_tier:'priority',...input}});assert.match(r.raw,/synthetic-ok/);
       if(stream)assert.match(r.raw,/response.completed|\[DONE\]/);
     }
   }
   await delay(2500);
   const logs=JSON.parse(sql(`SELECT COALESCE(json_agg(t),'[]') FROM (SELECT service_tier,stream,first_token_ms,duration_ms,actual_cost FROM usage_logs WHERE api_key_id=${textChannel.keyID} AND video_count=0) t`));
   assert.equal(logs.length,4);for(const log of logs){assert.equal(log.service_tier,'priority');assert(log.actual_cost>0);assert(log.duration_ms>=0);if(log.stream)assert(log.first_token_ms>=0)}return logs;
 });
 await step('all completed tasks billed once and all holds resolved',async()=>{
   const rows=JSON.parse(sql(`SELECT json_build_object('duplicates',(SELECT count(*) FROM (SELECT request_id FROM usage_logs WHERE user_id=${user.id} GROUP BY request_id HAVING count(*)>1) x),'pending',(SELECT count(*) FROM video_tasks WHERE user_id=${user.id} AND status IN ('queued','processing')),'frozen',(SELECT frozen_balance FROM users WHERE id=${user.id}))`));
   assert.equal(rows.duplicates,0);assert.equal(rows.pending,0);assert.equal(rows.frozen,0);return rows;
 });
 console.log('ALL LOCAL SIMULATIONS PASSED',evidence.length,'report:',path.join(dir,'acceptance-'+runID+'.json'));
})().catch(e=>{console.error(e.stack);process.exitCode=1});
