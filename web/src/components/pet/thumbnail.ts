// 宠物缩略图：构建期已用 Rive CLI 从【工程】预渲染好的静帧 PNG（web/public/pets/thumbs/，
// 生成脚本 web/pets/gen-thumbs.mts，产物入库——免费计划发布的 .riv 每次实例加载先播 ~2.5s
// 黑底 logo 开屏，运行时离屏渲染绕不开它，所以改读静态图）。
// 图鉴 36 格 + 首页卡 / 总览卡 / 领养卡都用它；舞台（要动的）用 PetStage.vue，
// 开屏封面也复用同一张静帧（petThumbUrl）。
// - 保持 petThumbnail() 签名不变（调用方零改动）：拼约定 URL，HEAD 校验存在后 resolve URL；
//   缺图 resolve ''，调用方显示表情占位。缺失会被 SPA 兜底成 index.html（200 + text/html），
//   所以按 content-type 区分，别只看状态码。
// - 同一 key 的并发请求合并成一个 Promise；失败不锁存（从缓存删掉，下次调用重试）。
import type { PetSpeciesKey, PetStageLevel, PetVariant } from '../../types'

/** 缩略图约定 URL（带环境背景的 Scene 静帧；PetStage 的开屏封面也用它；缺图时 <img> 会走 error） */
export function petThumbUrl(
  species: PetSpeciesKey,
  breed: string,
  variant: PetVariant,
  stage: PetStageLevel,
): string {
  return `/pets/thumbs/${species}-${breed}-${variant}-${stage}.png`
}

/** 透明底剪影约定 URL（仅 12 张，专供图鉴未发现格 brightness-0 剪影使用） */
export function petSilhouetteUrl(species: PetSpeciesKey, breed: string): string {
  return `/pets/thumbs/sil-${species}-${breed}.png`
}

async function exists(url: string): Promise<boolean> {
  const r = await fetch(url, { method: 'HEAD' })
  return r.ok && /image\/png/i.test(r.headers.get('content-type') ?? '')
}

const cache = new Map<string, Promise<string>>()

function cachedUrl(key: string, url: string): Promise<string> {
  let p = cache.get(key)
  if (!p) {
    p = exists(url)
      .then((ok) => (ok ? url : ''))
      .catch(() => {
        cache.delete(key) // 网络失败不锁存：同 key 下次调用重试
        return ''
      })
    cache.set(key, p)
  }
  return p
}

export function petThumbnail(
  species: PetSpeciesKey,
  breed: string,
  variant: PetVariant,
  stage: PetStageLevel,
): Promise<string> {
  return cachedUrl(`${species}:${breed}:${variant}:${stage}`, petThumbUrl(species, breed, variant, stage))
}

export function petSilhouette(species: PetSpeciesKey, breed: string): Promise<string> {
  return cachedUrl(`sil:${species}:${breed}`, petSilhouetteUrl(species, breed))
}
