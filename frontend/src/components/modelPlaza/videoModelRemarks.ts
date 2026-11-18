import { videoModelGuide } from './videoModelGuide'
import type { PublicVideoCapability } from '@/api/modelPlaza'

export interface VideoModelRemark {
  key: string
  values?: Record<string, string | number>
}

const guides = new Map<string, typeof videoModelGuide[number]>(videoModelGuide.map(doc => [doc.model, doc]))

export function videoCapabilityRemarks(spec: PublicVideoCapability): VideoModelRemark[] {
  const rows: VideoModelRemark[] = []
  if (spec.min_reference_images > 0) rows.push({key:'imagesRequired',values:{min:spec.min_reference_images,max:spec.max_reference_images}})
  else if (spec.max_reference_images > 0) rows.push({key:'imageLimit',values:{count:spec.max_reference_images}})
  if (spec.modes?.includes('frames2video')) rows.push({key:'frames'})
  if (spec.durations?.length) rows.push({key:'fixedDuration',values:{seconds:spec.durations.join(' / ')}})
  else rows.push({key:'duration',values:{min:spec.min_duration,max:spec.max_duration}})
  rows.push({key:'resolutions',values:{value:spec.resolutions.join(' / ')}})
  if (spec.max_reference_videos > 0) rows.push({key:'videoLimit',values:{count:spec.max_reference_videos}})
  if (spec.max_reference_audio > 0) rows.push({key:'audioLimit',values:{count:spec.max_reference_audio}})
  return rows
}

export function videoModelRemarks(name: string): VideoModelRemark[] {
  const doc = guides.get(name)
  if (!doc) return []

  const remarks: VideoModelRemark[] = []
  const [minImages, maxImages] = doc.images.split('-').map(Number)
  if (minImages > 0) {
    remarks.push({ key: 'imageOnly' })
    remarks.push(minImages === 1 && maxImages === 1
      ? { key: 'firstFrameRequired' }
      : { key: 'imagesRequired', values: { min: minImages, max: maxImages } })
  } else if (maxImages > 0) {
    remarks.push({ key: 'imageLimit', values: { count: maxImages } })
  } else {
    remarks.push({ key: 'textOnly' })
  }
  if (doc.modes.includes('frames2video')) remarks.push({ key: 'frames' })
  const [minSeconds, maxSeconds] = doc.seconds.split('-')
  remarks.push(maxSeconds
    ? { key: 'duration', values: { min: minSeconds, max: maxSeconds } }
    : { key: 'fixedDuration', values: { seconds: minSeconds } })
  if (doc.resolutions.split(' / ').length <= 2) {
    remarks.push({ key: 'resolutions', values: { value: doc.resolutions } })
  }
  if (doc.videos > 0) remarks.push({ key: 'videoLimit', values: { count: doc.videos } })
  else if (name === 'MiniMax-H3-自部署' || name.endsWith('-p')) remarks.push({ key: 'noVideo' })
  if (doc.audios > 0) remarks.push({ key: 'audioLimit', values: { count: doc.audios } })
  if (name === 'seedance2.0-933-V' || name === 'seedance2.5' || name.startsWith('gemini-omni-')) {
    remarks.push({ key: 'portraitLandscape' })
  }
  if (name === 'minimax-h3-lh') remarks.push({ key: 'explicitSeconds' })
  if (name.startsWith('gemini-omni-')) remarks.push({ key: 'omniResolution' })
  if (name === 'gemini-omni-1.2-flash') remarks.push({ key: 'reasoning' })
  return remarks
}
