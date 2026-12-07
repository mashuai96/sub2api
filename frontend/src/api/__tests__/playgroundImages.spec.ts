import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { listPlaygroundImageModels, submitPlaygroundImage, readPlaygroundImageTask, safeImageResultURL, downloadPlaygroundImage, readPlaygroundImageContent, imageContentPaths } from '../playgroundImages'
const mocks=vi.hoisted(()=>({request:vi.fn(),json:vi.fn()}))
vi.mock('../workspaceGateway',()=>({gatewayRequest:mocks.request,readGatewayJSON:mocks.json}))
const id='imgtask_'+'a'.repeat(32)
const rpc=(value:unknown)=>({result:{content:[{type:'text',text:JSON.stringify(value)}]}})
beforeEach(()=>{vi.clearAllMocks();mocks.request.mockResolvedValue({});mocks.json.mockResolvedValue(rpc({id,status:'processing'}))})
afterEach(()=>vi.unstubAllGlobals())
describe('playground image transport',()=>{
 it('keeps only content routes belonging to this exact task and reads them with the original key',async()=>{
  const path='/v1/images/tasks/'+id+'/content/0'
  expect(imageContentPaths(id,[path,path,'https://other.test/x',path+'?key=x',path+'/../1',path.replace(id,'imgtask_'+'b'.repeat(32))])).toEqual([path])
  mocks.json.mockResolvedValue(rpc({id,status:'completed',image_content_paths:[path],image_urls:[]}))
  expect((await readPlaygroundImageTask('original-key',id)).image_content_paths).toEqual([path])
  mocks.request.mockResolvedValue(new Response(new Uint8Array([137,80,78,71]),{headers:{'Content-Type':'image/png'}}))
  const blob=await readPlaygroundImageContent('original-key',id,path)
  expect(blob.type).toBe('image/png');expect(blob.size).toBe(4)
  expect(mocks.request).toHaveBeenLastCalledWith(path,'original-key',expect.any(Object))
  await expect(readPlaygroundImageContent('original-key',id,'https://storage.test/a')).rejects.toThrow()
 })
 it('does not render HTML as an image or retry a failed content read',async()=>{
  mocks.request.mockResolvedValue(new Response('<html>bad</html>',{headers:{'Content-Type':'text/html'}}))
  await expect(readPlaygroundImageContent('key',id,'/v1/images/tasks/'+id+'/content/0')).rejects.toThrow('unavailable')
  expect(mocks.request).toHaveBeenCalledTimes(1)
 })
 it('reads a dedicated image catalog and removes duplicate and malformed entries',async()=>{
  mocks.json.mockResolvedValue(rpc({data:[{id:'image-a',provider:'fixture'},{id:'image-a'},{id:5},null,{id:'image-b'}]}))
  expect(await listPlaygroundImageModels('secret-key')).toEqual([{id:'image-a',provider:'fixture'},{id:'image-b',provider:undefined}])
  expect(mocks.request.mock.calls[0][0]).toBe('/api/mcp/image');expect(mocks.request.mock.calls[0][2].body.params.name).toBe('list_image_models')
 })
 it('submits once through the original image tool and omits default optional parameters',async()=>{
  const task=await submitPlaygroundImage('secret-key',{model:'image-a',prompt:'  landscape  '})
  expect(task.id).toBe(id);expect(mocks.request).toHaveBeenCalledTimes(1)
  const body=mocks.request.mock.calls[0][2].body;expect(body.params).toEqual({name:'generate_image',arguments:{model:'image-a',prompt:'landscape'}})
  expect(JSON.stringify(body)).not.toContain('secret-key');expect(body.params.arguments).not.toHaveProperty('n')
 })
 it('only forwards configured size and quality',async()=>{
  await submitPlaygroundImage('key',{model:'image-a',prompt:'test',size:'1536x1024',quality:'high'})
  expect(mocks.request.mock.calls[0][2].body.params.arguments).toEqual({model:'image-a',prompt:'test',size:'1536x1024',quality:'high'})
 })
 it.each([new Error('network'),new Error('timeout')])('never retries a generation failure',async failure=>{
  mocks.request.mockRejectedValue(failure)
  await expect(submitPlaygroundImage('key',{model:'image-a',prompt:'test'})).rejects.toMatchObject({uncertain:true})
  expect(mocks.request).toHaveBeenCalledTimes(1)
 })
 it('preserves uncertainty for missing identity or tool rejection and never exposes tool text',async()=>{
  mocks.json.mockResolvedValue({result:{isError:true,content:[{type:'text',text:'PRIVATE-UPSTREAM-SECRET'}]}})
  await expect(submitPlaygroundImage('key',{model:'image-a',prompt:'test'})).rejects.toMatchObject({message:'Image operation could not be confirmed',uncertain:true})
  mocks.json.mockResolvedValue(rpc({status:'completed'}));await expect(submitPlaygroundImage('key',{model:'image-a',prompt:'test'})).rejects.toMatchObject({uncertain:true})
 })
 it('reads exactly the requested task, with sanitized deduplicated result URLs',async()=>{
  mocks.json.mockResolvedValue(rpc({id,status:'completed',image_urls:['https://images.example/result.png','javascript:alert(1)','https://bad:secret@images.example/a','http://remote.example/a','https://images.example/result.png']}))
  expect((await readPlaygroundImageTask('original-key',id)).image_urls).toEqual(['https://images.example/result.png'])
  expect(mocks.request.mock.calls[0][1]).toBe('original-key');expect(mocks.request.mock.calls[0][2].body.params).toEqual({name:'get_image_task',arguments:{task_id:id}})
  mocks.json.mockResolvedValue(rpc({id:'imgtask_'+'b'.repeat(32),status:'completed'}))
  await expect(readPlaygroundImageTask('original-key',id)).rejects.toMatchObject({uncertain:false})
 })
 it('rejects invalid IDs before dispatch and only permits HTTPS or same-origin image results',async()=>{
  await expect(readPlaygroundImageTask('key','../../admin')).rejects.toThrow();expect(mocks.request).not.toHaveBeenCalled()
  expect(safeImageResultURL('data:image/png;base64,a')).toBeUndefined();expect(safeImageResultURL('file:///tmp/a')).toBeUndefined()
  expect(safeImageResultURL('/fixture.svg')).toBe(window.location.origin+'/fixture.svg')
 })
 it('downloads without credentials or auth headers and rejects unsafe media',async()=>{
  const fetch=vi.fn().mockResolvedValue({ok:true,headers:new Headers({'Content-Type':'text/html'}),body:{cancel:vi.fn().mockResolvedValue(undefined)}});vi.stubGlobal('fetch',fetch)
  await expect(downloadPlaygroundImage('https://images.example/result','test')).rejects.toThrow('unavailable')
  expect(fetch).toHaveBeenCalledWith('https://images.example/result',expect.objectContaining({credentials:'omit',redirect:'error',referrerPolicy:'no-referrer'}))
  expect(fetch.mock.calls[0][1]).not.toHaveProperty('headers')
 })
})
