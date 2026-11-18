import type { PublicVideoCapability } from '@/api/modelPlaza'

export interface VideoDoc {model:string;seconds:string;resolutions:string;modes:string;images:string;videos:number;audios:number;spec?:PublicVideoCapability}
export type VideoExampleMode = 'text' | 'image' | 'frames' | 'reference' | 'audio'
export type ExampleLanguage = 'curl' | 'python' | 'node'
export type ExampleAction = 'request' | 'poll' | 'download' | 'workflow'

export function videoFamily(name: string): string {
  if (/seedance|^S-2.5/i.test(name)) return 'ByteDance · Seedance'
  if (/^veo/i.test(name)) return 'Google · Veo'
  if (/omni/i.test(name)) return 'Google · Gemini Omni'
  if (/grok/i.test(name)) return 'xAI · Grok'
  if (/minimax/i.test(name)) return 'MiniMax · H3'
  if (/^wan/i.test(name)) return 'Alibaba · Wan'
  if (/muse/i.test(name)) return 'Muse'
  return 'Video'
}

export function videoOptions(doc: VideoDoc): string[] {
  if(doc.spec) return (doc.spec.fields ?? []).filter(f=>['generate_audio','watermark','reasoning_effort','seed','negative_prompt'].includes(f))
  if (doc.model === 'seedance2.5' || doc.model === 'seedance2.0-933-V') return ['generate_audio', 'watermark']
  if (doc.model === 'gemini-omni-1.2-flash') return ['reasoning_effort']
  return []
}

export function videoRatios(doc: VideoDoc): string[] {
  if(doc.spec) return doc.spec.aspect_ratios ?? []
  if (doc.model.startsWith('wan')) return doc.model.endsWith('-p') ? ['adaptive','16:9','9:16','1:1'] : ['adaptive','16:9','9:16','1:1','4:3','3:4','21:9']
  if (doc.model.startsWith('S-2.5')) return ['16:9','9:16','1:1']
  if (doc.model.startsWith('grok')) return ['16:9','9:16','1:1','4:3','3:4','2:3','3:2']
  if (doc.model === 'minimax_h3') return ['21:9','16:9','4:3','1:1','3:4','9:16']
  if (doc.model === 'MiniMax-H3-自部署') return ['16:9','9:16','1:1','2:3','3:2','3:4','4:3','21:9']
  return ['16:9','9:16']
}

export function exampleModes(doc: VideoDoc): VideoExampleMode[] {
  const modes: VideoExampleMode[] = []
  if (doc.modes.includes('text2video')) modes.push('text')
  if (Number(doc.images.split('-')[1]) > 0 && (doc.modes.includes('image2video') || doc.modes.includes('reference'))) modes.push('image')
  if (doc.modes.includes('frames2video')) modes.push('frames')
  if (doc.videos > 0 && doc.modes.includes('reference')) modes.push('reference')
  if (doc.audios > 0 && doc.modes.includes('reference')) modes.push('audio')
  return modes
}

export function videoPayload(doc: VideoDoc, mode: VideoExampleMode): Record<string, unknown> {
  if (!exampleModes(doc).includes(mode)) throw new Error('Unsupported example mode')
  const resolutions = doc.resolutions.split(' / ')
  const body: Record<string, unknown> = {
    model: doc.model, prompt: 'A slow camera move over the ocean', seconds: Number(doc.seconds.split('-')[0]),
    resolution: resolutions.includes('720p') ? '720p' : resolutions[0], aspect_ratio: '16:9', mode: 'text2video'
  }
  if (mode === 'image') {
    body.mode = doc.modes.includes('image2video') ? 'image2video' : 'reference'
    if (doc.spec && body.mode === 'image2video') body.input_reference = 'https://example.com/reference.png'
    else body.reference_images = ['https://example.com/reference.png']
  } else if (mode === 'frames') {
    body.mode = 'frames2video'; body.first_frame = 'https://example.com/first.png'; body.last_frame = 'https://example.com/last.png'
  } else if (mode === 'reference') {
    body.mode = 'reference'; body.reference_videos = ['https://example.com/reference.mp4']
  } else if (mode === 'audio') {
    body.mode = 'reference'; body.reference_audio = ['https://example.com/reference.mp3']
    if (Number(doc.images.split('-')[0]) > 0) body.reference_images = ['https://example.com/reference.png']
  }
  if(doc.spec) {
    body.seconds=doc.spec.durations?.[0] ?? doc.spec.min_duration
    body.resolution=doc.spec.default_resolution || doc.spec.resolutions[0]
    if(doc.spec.fields?.includes('aspect_ratio') && videoRatios(doc).length) body.aspect_ratio=videoRatios(doc).includes('16:9')?'16:9':videoRatios(doc)[0]
    else delete body.aspect_ratio
    if(mode==='image' && body.mode==='reference') body.reference_images=Array.from({length:Math.max(1,doc.spec.reference_mode_min_images)},(_,i)=>`https://example.com/reference-${i+1}.png`)
    if(mode==='audio' && (doc.spec.audio_requires_visual || doc.spec.min_reference_images>0)) body.reference_images=['https://example.com/reference.png']
  }
  return body
}

export function videoExample(doc: VideoDoc, mode: VideoExampleMode, language: ExampleLanguage, action: ExampleAction, origin: string): string {
  const base = origin + '/v1/videos', body = JSON.stringify(videoPayload(doc, mode), null, 2)
  if (language === 'curl') {
    const auth = '-H "Authorization: Bearer $SUB_API_KEY"'
    const create = `curl --fail-with-body '${base}' \\\n  ${auth} \\\n  -H 'Content-Type: application/json' \\\n  -H 'Idempotency-Key: YOUR_UNIQUE_JOB_ID' \\\n  -d '${body}'`
    const poll = `TASK_ID=YOUR_TASK_ID\ncurl --fail-with-body "${base}/$TASK_ID" ${auth}`
    const download = `TASK_ID=YOUR_TASK_ID\ncurl --fail-with-body -L "${base}/$TASK_ID/content" ${auth} -o video.mp4`
    if (action === 'request') return create
    if (action === 'poll') return poll
    if (action === 'download') return download
    return `# Requires jq. Set SUB_API_KEY and a unique Idempotency-Key first.\nset -e\nTASK_ID=$(${create} | jq -er '.id')\necho "$TASK_ID"\nDONE=0\nfor i in $(seq 1 180); do\n  TASK=$(curl --fail-with-body -sS "${base}/$TASK_ID" ${auth})\n  STATE=$(printf '%s' "$TASK" | jq -r '.status')\n  [ "$STATE" = completed ] && DONE=1 && break\n  if [ "$STATE" = failed ]; then printf '%s\\n' "$TASK"; exit 1; fi\n  sleep 5\ndone\n[ "$DONE" = 1 ] || { echo "Polling timed out. Keep $TASK_ID and query again; do not create again."; exit 1; }\ncurl --fail-with-body -L "${base}/$TASK_ID/content" ${auth} -o video.mp4`
  }
  if (language === 'python') {
    const intro = `import os\nimport json\nimport time\nimport requests\n\nBASE = ${JSON.stringify(base)}\nHEADERS = {"Authorization": "Bearer " + os.environ["SUB_API_KEY"]}\n\ndef read_json(response):\n    if not response.ok:\n        raise RuntimeError(str(response.status_code) + " " + response.text)\n    return response.json()\n`
    const create = `task = read_json(requests.post(BASE, headers={**HEADERS, "Idempotency-Key": "YOUR_UNIQUE_JOB_ID"},\n    json=json.loads(r'''${body}'''), timeout=120))\nprint(task["id"])`
    const poll = `task_id = "YOUR_TASK_ID"\ntask = read_json(requests.get(BASE + "/" + task_id, headers=HEADERS, timeout=60))\nprint(task)`
    const download = `task_id = "YOUR_TASK_ID"\nwith requests.get(BASE + "/" + task_id + "/content", headers=HEADERS, stream=True, timeout=120) as result:\n    result.raise_for_status()\n    with open("video.mp4", "wb") as output:\n        for chunk in result.iter_content(1024 * 1024):\n            output.write(chunk)`
    if (action === 'request') return intro + '\n' + create
    if (action === 'poll') return intro + '\n' + poll
    if (action === 'download') return intro + '\n' + download
    return intro + '\n' + create + `\ntask_id = task["id"]\ndeadline = time.monotonic() + 900\nwhile task["status"] != "completed":\n    if task["status"] == "failed":\n        raise RuntimeError(task.get("error"))\n    if time.monotonic() >= deadline:\n        raise TimeoutError("Keep task ID " + task_id + "; query again, do not create again")\n    time.sleep(5)\n    task = read_json(requests.get(BASE + "/" + task_id, headers=HEADERS, timeout=60))\n` + download.replace('task_id = "YOUR_TASK_ID"\n', '')
  }
  const intro = `import { writeFile } from 'node:fs/promises';\nconst BASE = ${JSON.stringify(base)};\nconst headers = { Authorization: 'Bearer ' + process.env.SUB_API_KEY };\nasync function readJSON(response) {\n  const text = await response.text();\n  if (!response.ok) throw new Error(response.status + ' ' + text);\n  return JSON.parse(text);\n}\n`
  const create = `let task = await readJSON(await fetch(BASE, {\n  method: 'POST', signal: AbortSignal.timeout(120000),\n  headers: { ...headers, 'Content-Type': 'application/json', 'Idempotency-Key': 'YOUR_UNIQUE_JOB_ID' },\n  body: JSON.stringify(${body})\n}));\nconsole.log(task.id);`
  const poll = `const taskId = 'YOUR_TASK_ID';\nconsole.log(await readJSON(await fetch(BASE + '/' + taskId, { headers, signal: AbortSignal.timeout(60000) })));`
  const download = `const taskId = 'YOUR_TASK_ID';\nconst result = await fetch(BASE + '/' + taskId + '/content', { headers, signal: AbortSignal.timeout(120000) });\nif (!result.ok) throw new Error(result.status + ' ' + await result.text());\nawait writeFile('video.mp4', Buffer.from(await result.arrayBuffer()));`
  if (action === 'request') return intro + '\n' + create
  if (action === 'poll') return intro + '\n' + poll
  if (action === 'download') return intro + '\n' + download
  return intro + '\n' + create + `\nconst taskId = task.id;\nconst deadline = Date.now() + 900000;\nwhile (task.status !== 'completed') {\n  if (task.status === 'failed') throw new Error(JSON.stringify(task.error));\n  if (Date.now() >= deadline) throw new Error('Keep task ID ' + taskId + '; query again, do not create again');\n  await new Promise(resolve => setTimeout(resolve, 5000));\n  task = await readJSON(await fetch(BASE + '/' + taskId, { headers, signal: AbortSignal.timeout(60000) }));\n}\n` + download.replace("const taskId = 'YOUR_TASK_ID';\n", '')
}
