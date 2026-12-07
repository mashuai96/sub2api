// Local-only deployment preparation. Never reads SSH or production credentials.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { execFileSync } = require('node:child_process');
const root = path.resolve(__dirname, '..');
const output = path.join(root, '.build/video-local');
fs.mkdirSync(output, { recursive: true });
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8', maxBuffer: 32 << 20 });
const mode = process.argv[2] || 'prepare';
const envFile = path.join(output, 'local.env');
const envValues = () => Object.fromEntries(fs.readFileSync(envFile,'utf8').trim().split(/\r?\n/).map(line=>{const i=line.indexOf('=');return [line.slice(0,i),line.slice(i+1)]}));
let observedContainers = [];
const configHash = (c, mounts=c.Mounts) => crypto.createHash('sha256').update(JSON.stringify({config:c.Config,host:c.HostConfig,mounts,networks:c.NetworkSettings.Networks})).digest('hex');
function permutations(items) {
  if(items.length<2)return [items];
  return items.flatMap((item,i)=>permutations(items.filter((_,j)=>j!==i)).map(rest=>[item,...rest]));
}
function snapshot(name) {
  const ids = docker('ps', '-aq').trim().split(/\s+/).filter(Boolean);
  const containers = ids.length ? JSON.parse(docker('inspect', ...ids)) : [];
  observedContainers = containers;
  const selected = containers.map(c => ({ id: c.Id, name: c.Name, startedAt: c.State.StartedAt,
    status: c.State.Status, image: c.Image,
    configHash: configHash(c) }));
  fs.writeFileSync(path.join(output, name + '.json'), JSON.stringify(selected, null, 2));
  return selected;
}
if (mode === 'prepare') {
  const context = docker('context', 'show').trim();
  const endpoint = JSON.parse(docker('context', 'inspect', context))[0].Endpoints.docker.Host;
  if (!endpoint.startsWith('npipe://') && !endpoint.startsWith('unix://')) throw new Error('Refusing a remote Docker context');
  if (!fs.existsSync(path.join(output, 'before.json'))) snapshot('before');
  if (!fs.existsSync(envFile)) {
    const env = Object.fromEntries(['LOCAL_DB_PASSWORD','LOCAL_S3_PASSWORD','LOCAL_ADMIN_PASSWORD','LOCAL_JWT_SECRET','LOCAL_TOTP_KEY'].map(k=>[k,crypto.randomBytes(32).toString('hex')]));
    fs.writeFileSync(envFile, Object.entries(env).map(([k,v])=>`${k}=${v}`).join('\n')+'\n', { mode:0o600, flag:'wx' });
  }
  fs.mkdirSync(path.join(output, 'image'), { recursive: true });
  console.log('Prepared isolated local runtime:', output, 'Docker:', context);
} else if (mode === 'storage') {
  const env = envValues();
  execFileSync('docker',['run','--rm','--network','sub-ms-video-local-isolated','-e','MC_HOST_local',
    'quay.io/minio/mc:latest','mb','--ignore-existing','local/sub-ms-video-local'],{
    env:{...process.env,MC_HOST_local:'http://submslocal:'+env.LOCAL_S3_PASSWORD+'@sub-ms-video-local-storage:19092'},stdio:'inherit'});
} else if (mode === 'integration') {
  const env = envValues();
  const database = 'sub_ms_video_test_' + Date.now().toString(36);
  docker('exec','sub-ms-video-local-postgres','createdb','-U','sub_ms_local',database);
  const result = execFileSync('docker',['run','--rm','--network','container:sub-ms-video-local-postgres','-e','VIDEO_TEST_POSTGRES_DSN',
    '-v',path.join(root,'.build/video-port-postgres-batches.test')+':/test:ro','golang:1.27-bookworm','/test','-test.v','-test.timeout=4m','-test.run=TestVideoPortPostgres'],{
    env:{...process.env,VIDEO_TEST_POSTGRES_DSN:'postgres://sub_ms_local:'+env.LOCAL_DB_PASSWORD+'@127.0.0.1:5432/'+database+'?sslmode=disable'},encoding:'utf8',maxBuffer:16<<20});
  fs.writeFileSync(path.join(output,database+'.log'),result);
  if (!result.includes('--- PASS: TestVideoPortPostgres ')) throw new Error('PostgreSQL acceptance did not run; build with -tags video_integration');
  console.log(result);
} else if (mode === 'images') {
  fs.copyFileSync(path.join(output,'channel-image/sub2api'),path.join(output,'image/sub2api'));
  fs.copyFileSync(path.join(root,'.build/video-fixture'),path.join(output,'image/video-fixture'));
  for (const [target,tag] of [['app','local/sub-ms:video-channel-pricing-20261110-r2'],['fixture','local/sub-ms-video-fixture:20261109']]) {
    if (process.argv[3] && process.argv[3] !== target) continue;
    execFileSync('docker',['build','--network=none','-f',path.join(root,'deploy/Dockerfile.video-local'),'--target',target,'-t',tag,path.join(output,'image')],{stdio:'inherit'});
  }
} else if (mode === 'verify-preserved') {
  const before = JSON.parse(fs.readFileSync(path.join(output,'before.json'))), after = snapshot('after');
  const map = new Map(after.map(c=>[c.id,c]));
  const orderOnly=[];
  for (const c of before) {
    const current=map.get(c.id);
    if (JSON.stringify(current)===JSON.stringify(c))continue;
    const raw=observedContainers.find(x=>x.Id===c.id);
    // Docker can reorder mount arrays. Reproduce the ORIGINAL hash exactly;
    // do not ignore or replace any mount/config values in the saved baseline.
    if(current && JSON.stringify({...current,configHash:c.configHash})===JSON.stringify(c) && raw.Mounts.length<=6 &&
      permutations(raw.Mounts).some(mounts=>configHash(raw,mounts)===c.configHash)) {
      orderOnly.push(c.name);continue;
    }
    throw new Error('Unrelated container changed: '+c.name);
  }
  fs.writeFileSync(path.join(output,'preservation.json'),JSON.stringify({passed:true,count:before.length,mountOrderOnly:orderOnly},null,2));
  console.log('All '+before.length+' pre-existing containers preserved, including stopped containers.');
} else throw new Error('Unknown operation');
