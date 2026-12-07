// A fresh, synthetic-only environment. Never adopts an existing application.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const assert = require('node:assert/strict');
const net = require('node:net');
const { execFileSync } = require('node:child_process');
const root = path.resolve(__dirname, '..');
const docker = (...args) => execFileSync('docker', ['--context', 'desktop-linux', ...args], {encoding:'utf8',maxBuffer:16<<20});
const hash = value => crypto.createHash('sha256').update(JSON.stringify(value)).digest('hex');
const inspect = name => JSON.parse(docker('inspect',name))[0];
const sleep = ms => new Promise(resolve=>setTimeout(resolve,ms));
function snapshot() {
  const ids=docker('ps','-aq').trim().split(/\s+/).filter(Boolean);
  return ids.map(id=>{const c=inspect(id);return {id,name:c.Name,started:c.State.StartedAt,image:c.Image,
    configuration:hash({config:c.Config,host:c.HostConfig,mounts:[...c.Mounts].sort((a,b)=>a.Destination.localeCompare(b.Destination)),networks:c.NetworkSettings.Networks})};});
}
async function freePort(port) {
  const server=net.createServer();
  await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(port,'127.0.0.1',resolve);});
  await new Promise(resolve=>server.close(resolve));
}
async function prepare(image) {
  assert.match(image,/^riyue\/sub2api:2\.20\.5-ms\.29$/);
  const context=JSON.parse(docker('context','inspect','desktop-linux'))[0];
  assert.match(context.Endpoints.docker.Host,/^(npipe|unix):\/\//);
  docker('image','inspect',image);
  for(const port of [19190,19192,19193])await freePort(port);
  const project='sub-ms-release-check-'+Date.now().toString(36), network=project+'-isolated';
  const dir=path.join(root,'.build',project);fs.mkdirSync(dir,{recursive:false});
  const values=Object.fromEntries(['LOCAL_DB_PASSWORD','LOCAL_S3_PASSWORD','LOCAL_ADMIN_PASSWORD','LOCAL_JWT_SECRET','LOCAL_TOTP_KEY'].map(k=>[k,crypto.randomBytes(32).toString('hex')]));
  fs.writeFileSync(path.join(dir,'local.env'),Object.entries(values).map(([k,v])=>`${k}=${v}`).join('\n')+'\n',{mode:0o600,flag:'wx'});
  fs.writeFileSync(path.join(dir,'before.json'),JSON.stringify(snapshot(),null,2));
  const state={project,network,database:'sub_ms_release_check',base:'http://127.0.0.1:19190',fixture:'http://127.0.0.1:19193',origin:'http://203.0.113.20:8081',storagePort:19192,image};
  const statePath=path.join(dir,'state.json');fs.writeFileSync(statePath,JSON.stringify(state,null,2));
  const named=(name,ip,service)=>({container_name:project+'-'+name,labels:{'io.riyue.release-sandbox':project},networks:{isolated:{ipv4_address:ip}},...service});
  const fixtureImage='local/sub-ms-video-fixture:release-ready-20261111';
  const compose={name:project,services:{
    postgres:named('postgres','203.0.113.18',{image:'postgres:16-alpine',environment:{POSTGRES_USER:'sub_ms_local',POSTGRES_DB:state.database,POSTGRES_PASSWORD:values.LOCAL_DB_PASSWORD},volumes:['database:/var/lib/postgresql/data'],healthcheck:{test:['CMD-SHELL','pg_isready -U sub_ms_local -d '+state.database],interval:'2s',timeout:'2s',retries:60}}),
    redis:named('redis','203.0.113.22',{image:'redis:7-alpine',command:['redis-server','--appendonly','yes'],volumes:['redis:/data']}),
    storage:named('storage','203.0.113.19',{image:'quay.io/minio/minio@sha256:14cea493d9a34af32f524e538b8346cf79f3321eff8e708c1e2960462bd8936e',command:['server','/data','--address',':19092'],environment:{MINIO_ROOT_USER:'submslocal',MINIO_ROOT_PASSWORD:values.LOCAL_S3_PASSWORD},volumes:['storage:/data'],networks:{isolated:{ipv4_address:'203.0.113.19',aliases:['storage.localhost']}}}),
    fixture:named('fixture','203.0.113.20',{image:fixtureImage,environment:{FIXTURE_ORIGIN:state.origin}}),
    app:named('app','203.0.113.21',{image,init:true,mem_limit:'1536m',security_opt:['no-new-privileges:true'],depends_on:{postgres:{condition:'service_healthy'}},volumes:['app:/app/data'],environment:{
      AUTO_SETUP:'true',SERVER_HOST:'0.0.0.0',SERVER_PORT:'8080',SERVER_MODE:'release',RUN_MODE:'standard',DATABASE_HOST:'postgres',DATABASE_PORT:'5432',DATABASE_USER:'sub_ms_local',DATABASE_DBNAME:state.database,DATABASE_PASSWORD:values.LOCAL_DB_PASSWORD,DATABASE_SSLMODE:'disable',DATABASE_MAX_OPEN_CONNS:'20',DATABASE_MAX_IDLE_CONNS:'10',REDIS_HOST:'redis',REDIS_PORT:'6379',REDIS_DB:'0',ADMIN_EMAIL:'admin@sub-ms.local',ADMIN_PASSWORD:values.LOCAL_ADMIN_PASSWORD,JWT_SECRET:values.LOCAL_JWT_SECRET,TOTP_ENCRYPTION_KEY:values.LOCAL_TOTP_KEY,IMAGE_STORAGE_ENABLED:'true',IMAGE_STORAGE_ENDPOINT:'http://storage.localhost:19092',IMAGE_STORAGE_BUCKET:'sub-ms-video-local',IMAGE_STORAGE_REGION:'us-east-1',IMAGE_STORAGE_ACCESS_KEY_ID:'submslocal',IMAGE_STORAGE_SECRET_ACCESS_KEY:values.LOCAL_S3_PASSWORD,IMAGE_STORAGE_FORCE_PATH_STYLE:'true',IMAGE_STORAGE_PRESIGN_EXPIRY_HOURS:'1',TZ:'Asia/Shanghai'}}),
    ingress:named('ingress','203.0.113.23',{image:fixtureImage,read_only:true,cap_drop:['ALL'],security_opt:['no-new-privileges:true'],environment:{LOCAL_INGRESS:'true',FIXTURE_APP:'http://203.0.113.21:8080',FIXTURE_STORAGE:'http://203.0.113.19:19092',FIXTURE_ORIGIN:state.origin},ports:['127.0.0.1:19190:19090','127.0.0.1:19192:19092','127.0.0.1:19193:19093'],networks:{isolated:{ipv4_address:'203.0.113.23'},entry:{}}}),
  },networks:{isolated:{name:network,internal:true,ipam:{config:[{subnet:'203.0.113.16/28'}]}},entry:{}},volumes:{database:{},redis:{},storage:{},app:{}}};
  fs.writeFileSync(path.join(dir,'compose.json'),JSON.stringify(compose,null,2),{mode:0o600});
  docker('compose','-p',project,'-f',path.join(dir,'compose.json'),'up','-d');
  await sleep(3000);
  execFileSync('docker',['--context','desktop-linux','run','--rm','--network',network,'-e','MC_HOST_local','quay.io/minio/mc:latest','mb','--ignore-existing','local/sub-ms-video-local'],{encoding:'utf8',env:{...process.env,MC_HOST_local:'http://submslocal:'+values.LOCAL_S3_PASSWORD+'@storage.localhost:19092'}});
  fs.writeFileSync(path.join(root,'.build/release-ready-20261111/sandbox-path.txt'),statePath+'\n');
  console.log(JSON.stringify({state:statePath,project,base:state.base,syntheticOnly:true}));
}
function verify(statePath) {
  const state=JSON.parse(fs.readFileSync(statePath));assert.match(state.project,/^sub-ms-release-check-[a-z0-9]+$/);
  const before=JSON.parse(fs.readFileSync(path.join(path.dirname(statePath),'before.json'))),after=snapshot();
  for(const item of before)assert.deepEqual(after.find(c=>c.id===item.id),item,'Unrelated container changed: '+item.name);
  const result={passed:true,preserved:before.length};
  fs.writeFileSync(path.join(path.dirname(statePath),'preservation.json'),JSON.stringify(result));console.log(JSON.stringify(result));
}
(async()=>{if(process.argv[2]==='prepare')await prepare(process.argv[3]);else if(process.argv[2]==='verify')verify(path.resolve(process.argv[3]));else throw Error('prepare <candidate-image> or verify <state.json> required');})().catch(e=>{console.error(e.message);process.exitCode=1;});
