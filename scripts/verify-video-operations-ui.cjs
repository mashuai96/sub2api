// Local deployed assets; synthetic operations for destructive UI paths.
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const root=path.resolve(__dirname,'..'),dir=path.join(root,'.build/video-local');
const {chromium}=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_PATH,root].filter(Boolean)}));
const session=JSON.parse(fs.readFileSync(path.join(dir,'browser-session.json')));
assert.equal(session.base,'http://127.0.0.1:19090');
const output=path.join(dir,'operations-ui');fs.mkdirSync(output,{recursive:true});
const now=new Date().toISOString();
const row={id:'vidtask_synthetic_review',model:'Synthetic Video Model',status:'in_progress',stage:'review',progress:0,
  account_id:1,user_id:2,api_key_id:3,protocol:'json_video',provider_task_id:'',work_phase:'review',requires_review:true,
  retry_count:0,next_attempt_at:now,diagnostic:'VIDEO_SUBMIT_OUTCOME_UNKNOWN',hold_amount:1.5,actual_cost:null,created_at:Math.floor(Date.now()/1000)};
async function fit(page){assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'page overflows');
 const bad=await page.locator('[role=dialog] input,[role=dialog] textarea,[role=dialog] select').evaluateAll(es=>es.filter(e=>{const a=e.getBoundingClientRect(),b=e.parentElement.getBoundingClientRect();return a.width&&(a.right>b.right+2||a.left<b.left-2)}).map(e=>e.outerHTML));assert.deepEqual(bad,[])}
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.PLAYWRIGHT_CHANNEL?{channel:process.env.PLAYWRIGHT_CHANNEL}:{})});const results=[];
 try{
  for(const width of [1440,390,320]){
   const context=await browser.newContext({viewport:{width,height:1000},locale:'zh-CN'}),errors=[],writes=[];
   await context.addInitScript(({adminToken,admin})=>{localStorage.setItem('auth_token',adminToken);localStorage.setItem('auth_user',JSON.stringify(admin));localStorage.setItem('sub2api_locale','zh');localStorage.setItem(`admin_guide_${admin.id}_admin_v4_interactive`,'true')},session);
   await context.route('**/*',route=>new URL(route.request().url()).origin===session.base?route.continue():route.abort());
   const page=await context.newPage();page.on('pageerror',e=>errors.push(e.message));
   await page.goto(session.base+'/admin/video-tasks',{waitUntil:'networkidle'});
   await page.getByTestId('video-operations').waitFor();assert(await page.locator('tbody tr').count()>0);await fit(page);
   await page.screenshot({path:path.join(output,`live-${width}.png`),fullPage:true});
   await context.route('**/api/v1/admin/video-tasks**',async route=>{
    const req=route.request(),url=new URL(req.url());let data;
    if(req.method()==='POST'){writes.push(req.postDataJSON());data={accepted:true}}
    else if(url.pathname.endsWith('/actions'))data=[{id:1,actor_id:1,action:'retry',reason:'Synthetic reviewed action',created_at:now}];
    else data={items:[row],total:1};
    await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({code:0,data})});
   });
   await page.reload({waitUntil:'networkidle'});await page.getByText(row.id,{exact:true}).waitFor();
   await page.getByRole('button',{name:'任务管理',exact:true}).click();
   await page.getByText('Synthetic reviewed action',{exact:true}).waitFor();
   const execute=page.getByRole('button',{name:'确认执行',exact:true});assert(await execute.isDisabled());
   await page.getByLabel('上游任务 ID',{exact:true}).fill('fixture-reviewed');
   await page.getByLabel('核对依据与操作原因',{exact:true}).fill('Synthetic verified exact task ownership');
   assert(await execute.isDisabled());await page.getByRole('checkbox').last().check();assert(await execute.isEnabled());
   await fit(page);await page.screenshot({path:path.join(output,`review-${width}.png`),fullPage:true});
   await execute.click();await page.waitForFunction(()=>!document.querySelector('[role=dialog]'));
   assert.equal(writes.length,1);assert.equal(writes[0].action,'attach_provider_task');assert.equal(writes[0].provider_task_id,'fixture-reviewed');
   await page.getByRole('button',{name:'任务管理',exact:true}).click();await page.getByLabel('操作类型').selectOption('resolve_without_charge');
   assert(await execute.isDisabled());await page.getByLabel('核对依据与操作原因',{exact:true}).fill('Synthetic operator assumes upstream cost');await page.getByRole('checkbox').last().check();
   await execute.click();assert.equal(writes.length,2);assert.equal(writes[1].action,'resolve_without_charge');
   assert.deepEqual(errors,[]);results.push({width,liveList:true,guardedActions:2,pass:true});await context.close();
  }
  // The signed URL remains private and works in a browser without changing its Host.
  const c=JSON.parse(fs.readFileSync(path.join(dir,'channels.json')))[0];
  const api=await browser.newContext();const listing=await api.request.get(session.base+'/api/v1/admin/video-tasks?status=succeeded&limit=100',{headers:{Authorization:'Bearer '+session.adminToken}});
  const items=(await listing.json()).data.items;const own=items.find(r=>r.api_key_id===c.keyID);assert(own);
  const task=await api.request.get(session.base+'/v1/videos/tasks/'+own.id,{headers:{Authorization:'Bearer '+c.key}});const link=(await task.json()).video.url;
  assert.equal(new URL(link).hostname,'storage.localhost');const page=await api.newPage();
  const response=await page.goto(link,{waitUntil:'commit'});assert(response);assert.equal(response.status(),200);
  const downloaded={status:response.status(),bytes:Number(response.headers()['content-length'])};
  assert(downloaded.bytes>1<<20);results.push({signedBrowserDownload:downloaded,pass:true});await api.close();
  fs.writeFileSync(path.join(output,'result.json'),JSON.stringify({passed:true,results},null,2));console.log(JSON.stringify({passed:true,results}));
 }finally{await browser.close()}
})().catch(e=>{console.error(e.stack);process.exitCode=1});
