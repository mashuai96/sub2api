import { ref, watch, onBeforeUnmount, type Ref } from 'vue'
import type { ApiKey } from '@/types'
import { downloadPlaygroundImage, imageContentPaths, readPlaygroundImageContent, savePlaygroundImageBlob, type ImageTask } from '@/api/playgroundImages'
import { useWorkspaceLabels } from './useWorkspaceLabels'

// Object URLs belong only to this view and original key. Never persist them,
// place an API key in a URL, or send it to an object-storage address.
export function usePlaygroundImageResults(task: Readonly<Ref<(ImageTask & {keyId:number}) | null>>, key: Readonly<Ref<ApiKey | null>>, active: Readonly<Ref<boolean>>) {
  const { w } = useWorkspaceLabels()
  const displayURLs=ref<string[]>([]),previewLoading=ref(false),previewError=ref('')
  const blobs=new Map<string,Blob>()
  let controller:AbortController|undefined,version=0
  function release(){controller?.abort();for(const url of blobs.keys())URL.revokeObjectURL(url);blobs.clear();displayURLs.value=[];previewLoading.value=false;previewError.value=''}
  async function reloadPreview(){
    const expected=++version;release()
    const current=task.value,selected=key.value
    if(!active.value||!current||!selected||current.keyId!==selected.id||current.status!=='completed')return
    const paths=imageContentPaths(current.id,current.image_content_paths)
    if(!paths.length){displayURLs.value=current.image_urls;return}
    const c=new AbortController();controller=c;previewLoading.value=true
    try{
      // Serial, bounded reads keep a multi-image task from allocating unbounded memory.
      for(const path of paths){
        const blob=await readPlaygroundImageContent(selected.key,current.id,path,c.signal)
        if(c.signal.aborted||expected!==version)return
        const url=URL.createObjectURL(blob);blobs.set(url,blob);displayURLs.value=[...displayURLs.value,url]
      }
    }catch{
      if(!c.signal.aborted&&expected===version)previewError.value=w('图片已生成，但暂未读取成功。请重试读取；不会重新生成或再次计费。','Your image was generated but could not be loaded. Retry loading; no new generation will be submitted.')
    }finally{if(expected===version)previewLoading.value=false}
  }
  async function downloadResult(url:string,filename:string,signal?:AbortSignal){
    const blob=blobs.get(url)
    if(blob){savePlaygroundImageBlob(blob,filename);return}
    if(!displayURLs.value.includes(url))throw new Error('Image is not available in this task')
    await downloadPlaygroundImage(url,filename,signal)
  }
  watch(()=>[active.value,key.value?.id,key.value?.key,task.value?.id,task.value?.status,JSON.stringify(task.value?.image_content_paths),JSON.stringify(task.value?.image_urls)],()=>{void reloadPreview()},{immediate:true,flush:'sync'})
  onBeforeUnmount(()=>{version++;release()})
  return {displayURLs,previewLoading,previewError,reloadPreview,downloadResult}
}
