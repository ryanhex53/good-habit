<script setup lang="ts">
// 宠物形象：参数化内联 SVG（viewBox 0 0 200 200）。
// 四个物种共用「头 + 身 + 眼 + 腮红」骨架：按品种换耳形 / 尾形 / 花纹，按 breed + variant
// 从 palette() 取配色，按 stage 改头身比（幼崽头大身小、成年头小身大），
// 按 hunger / dirt / sick / happy 叠加状态层（半闭眼、污渍、异味波纹、「咕噜…」气泡、汗滴、爱心）。
// - 毛色只来自 palette()；眼珠墨色、腮红、污渍、汗滴、爱心、气泡是与品种无关的固定语义色，
//   全部是下面的常量，模板中不出现十六进制。
// - 呼吸 / 眨眼 / 爱心上浮是 CSS 动画：动画类只加在没有 transform 属性的 <g>/<path> 上
//   （CSS transform 会覆盖 transform 属性），定位用 transform-box（view-box / fill-box）。
//   全局 prefers-reduced-motion 规则会把它们压到近零。
// - 阈值不在前端推导：hunger / dirt / sick 由服务端给出，这里只负责画。
import { computed, useId } from 'vue'
import { SPECIES_LABEL, palette } from './catalog'
import {
  EARS_CAT,
  EARS_CORGI,
  EARS_DOG,
  HEART_PATH,
  HEARTS,
  POODLE_BODY_BUMPS,
  POODLE_HEAD_BUMPS,
  STRIPES_ORANGE_BODY,
  STRIPES_ORANGE_HEAD,
  STRIPES_TABBY_BODY,
  STRIPES_TABBY_HEAD,
  type EarSet,
} from './shapes'
import type { PetSpeciesKey, PetVariant } from '../../types'

const props = withDefaults(
  defineProps<{
    species: PetSpeciesKey
    breed: string
    variant: PetVariant
    stage: 0 | 1 | 2
    hunger?: 0 | 1 | 2
    dirt?: 0 | 1 | 2
    sick?: boolean
    happy?: boolean
    size?: number
    alt?: string // 无障碍名称；缺省为物种名
    backdrop?: boolean // 形象后垫一枚柔和圆盘：近白毛色在白色纸面上会"隐身"，白色表面上的小图（领养卡）才开
  }>(),
  { hunger: 0, dirt: 0, sick: false, happy: false, size: 160, backdrop: false },
)

// ---- 与品种无关的固定语义色 ----
const INK = '#2B2722' // 眼珠 / 鼻子 / 嘴 / 线条 / 地面阴影
const WHITE = '#FFFFFF' // 眼睛高光 / 气泡
const CHEEK = '#F2A39C' // 腮红
const DIRT = '#8A6B4A' // 污渍 / 异味波纹
const DROP = '#5FA8E0' // 汗滴
const HEART = '#E8533A' // 爱心

// ---- 派生状态（造型坐标见 shapes.ts）----
const p = computed(() => palette(props.species, props.breed, props.variant))
const breed = computed(() => props.breed)
const isBird = computed(() => props.species === 'chicken' || props.species === 'duck')
const isCat = computed(() => props.species === 'cat')
const isDog = computed(() => props.species === 'dog')

// 同页多个实例时 clipPath 的 id 不能撞
const uid = useId()
const headClipUrl = `url(#pet-head-${uid})`
const bodyClipUrl = `url(#pet-body-${uid})`

// 阶段比例：幼崽头 ×1.15 身 ×0.78；少年 ×1；成年头 ×0.9 身 ×1.22（头身比一眼可辨）
function stageScale(baby: number, adult: number): number {
  return props.stage === 0 ? baby : props.stage === 2 ? adult : 1
}
const headS = computed(() => stageScale(1.15, 0.9))
const bodyS = computed(() => stageScale(0.78, 1.22))
const headT = computed(() => `translate(100 80) scale(${headS.value}) translate(-100 -80)`)

// 英短脸更圆（略扁宽）
const headRx = computed(() => (breed.value === 'british' ? 41 : 38))
const headRy = computed(() => (breed.value === 'british' ? 37 : 38))

// 身体椭圆：鸟更小更靠上（给腿留位置），柯基也是（短腿），猫狗坐地
const body = computed(() => {
  switch (props.species) {
    case 'chicken':
      return { cx: 100, cy: 134, rx: 34, ry: 29 }
    case 'duck':
      return { cx: 100, cy: 136, rx: 38, ry: 30 }
    case 'dog':
      return breed.value === 'corgi' ? { cx: 100, cy: 138, rx: 40, ry: 31 } : { cx: 100, cy: 142, rx: 40, ry: 34 }
    default:
      return { cx: 100, cy: 142, rx: 40, ry: 34 }
  }
})
// 身体缩放枢轴放在偏下的位置：身长高时向上长，底边基本不离地
const pivotY = computed(() => body.value.cy + body.value.ry * 0.6)
const bodyT = computed(
  () => `translate(100 ${pivotY.value}) scale(${bodyS.value}) translate(-100 ${-pivotY.value})`,
)
// 哈士奇胸腹白毛更大片
const bellyDy = computed(() => (breed.value === 'husky' ? 1 : 5))
const bellyK = computed(() => (breed.value === 'husky' ? 0.82 : 0.66))

const eyeColor = computed(() => p.value.eye ?? INK)
// 哈士奇：脸是白肚色，深色帽盖住头顶
const faceColor = computed(() => (breed.value === 'husky' ? p.value.belly : p.value.body))
// 布偶眼罩是深色，嘴改用肚色才看得见
const mouthColor = computed(() => (breed.value === 'ragdoll' ? p.value.belly : INK))
const legColor = computed(() => (props.species === 'duck' ? p.value.earInner : p.value.accent))
// 布偶是重点色：尾巴也是深色
const tailColor = computed(() => (breed.value === 'ragdoll' ? p.value.accent : p.value.body))

// 耳形：猫高三角；柴犬 / 哈士奇矮三角；柯基大圆耳；金毛 / 泰迪垂耳
const earStyle = computed(() =>
  isCat.value ? 'cat' : breed.value === 'corgi' ? 'corgi' : breed.value === 'golden' || breed.value === 'poodle' ? 'floppy' : 'dog',
)
function earsOf(style: string): EarSet {
  return style === 'cat' ? EARS_CAT : style === 'corgi' ? EARS_CORGI : EARS_DOG
}
const ears = computed(() => earsOf(earStyle.value))
// 外耳颜色：布偶 / 哈士奇 / 垂耳犬用花纹色，三花左橙右黑，其余同体色
const earOuterL = computed(() => {
  if (isCat.value && (breed.value === 'ragdoll' || breed.value === 'calico')) return p.value.accent
  if (breed.value === 'husky' || earStyle.value === 'floppy') return p.value.accent
  return p.value.body
})
const earOuterR = computed(() =>
  isCat.value && breed.value === 'calico' ? (p.value.accent2 ?? p.value.accent) : earOuterL.value,
)

const headStripes = computed(() =>
  breed.value === 'tabby' ? STRIPES_TABBY_HEAD : breed.value === 'orange' ? STRIPES_ORANGE_HEAD : [],
)
const bodyStripes = computed(() =>
  breed.value === 'tabby' ? STRIPES_TABBY_BODY : breed.value === 'orange' ? STRIPES_ORANGE_BODY : [],
)
// 尾巴上的环纹（落在猫尾曲线上的点）
const tailBands = computed(() => {
  if (breed.value === 'tabby') return [[157, 145], [161, 132], [161, 123]]
  if (breed.value === 'orange') return [[161, 132], [161, 123]]
  return []
})
</script>

<template>
  <svg
    class="pet-sprite"
    viewBox="0 0 200 200"
    :width="size"
    :height="size"
    role="img"
    :aria-label="alt ?? SPECIES_LABEL[species]"
  >
    <defs>
      <clipPath :id="`pet-head-${uid}`">
        <ellipse cx="100" cy="80" :rx="headRx" :ry="headRy" />
      </clipPath>
      <clipPath :id="`pet-body-${uid}`">
        <ellipse :cx="body.cx" :cy="body.cy" :rx="body.rx" :ry="body.ry" />
      </clipPath>
    </defs>

    <!-- 背景圆盘（可选）：第一个元素、在呼吸组之外，不随动画动；颜色跟随主题令牌 -->
    <circle v-if="backdrop" cx="100" cy="118" r="86" style="fill: var(--color-base-300); fill-opacity: 0.55" />

    <!-- 地面阴影：不随呼吸动 -->
    <ellipse cx="100" cy="184" :rx="46 * bodyS" ry="7" :fill="INK" opacity=".16" />

    <g class="pet-breath" :style="sick ? { filter: 'saturate(.5)' } : undefined">
      <!-- 鸟腿 / 柯基短腿（在身体后面，从身体下缘露出来） -->
      <g v-if="isBird" :stroke="legColor" stroke-width="3" stroke-linecap="round" fill="none">
        <path d="M90 156 V179 M84 179 H96" />
        <path d="M110 156 V179 M104 179 H116" />
      </g>
      <path
        v-else-if="breed === 'corgi'"
        d="M85 160 V174 M115 160 V174"
        :stroke="p.body"
        stroke-width="11"
        stroke-linecap="round"
        fill="none"
      />

      <!-- 身体组：随阶段缩放 -->
      <g :transform="bodyT">
        <!-- 尾巴 / 尾羽（身后） -->
        <template v-if="isCat">
          <path
            d="M132 160 Q168 152 160 116"
            :stroke="tailColor"
            stroke-width="11"
            fill="none"
            stroke-linecap="round"
          />
          <circle v-for="b in tailBands" :key="b[1]" :cx="b[0]" :cy="b[1]" r="5.5" :fill="p.accent" />
        </template>
        <path
          v-else-if="breed === 'shiba'"
          d="M126 128 Q152 124 150 104 Q148 90 134 96"
          :stroke="p.body"
          stroke-width="9"
          fill="none"
          stroke-linecap="round"
        />
        <template v-else-if="breed === 'poodle'">
          <path d="M132 140 Q146 136 146 126" :stroke="p.body" stroke-width="5" fill="none" stroke-linecap="round" />
          <circle cx="146" cy="121" r="7.5" :fill="p.accent" />
        </template>
        <path
          v-else-if="isDog"
          d="M134 158 Q166 150 164 122"
          :stroke="p.body"
          :stroke-width="breed === 'husky' ? 12 : 10"
          fill="none"
          stroke-linecap="round"
        />
        <g v-else-if="stage === 2 && species === 'chicken'" :fill="p.accent">
          <ellipse cx="126" cy="118" rx="5.5" ry="16" transform="rotate(-32 126 118)" />
          <ellipse cx="135" cy="123" rx="5.5" ry="15" transform="rotate(-14 135 123)" />
          <ellipse cx="141" cy="131" rx="5" ry="13" />
        </g>
        <path
          v-else-if="stage === 2"
          d="M130 150 Q148 146 142 130"
          :stroke="p.accent"
          stroke-width="7"
          fill="none"
          stroke-linecap="round"
        />

        <!-- 泰迪身侧卷毛鼓包（身后）；左右对称，y 成对相同，key 必须带上 x -->
        <g v-if="breed === 'poodle'" :fill="p.body">
          <circle v-for="c in POODLE_BODY_BUMPS" :key="c[0] + ':' + c[1]" :cx="c[0]" :cy="c[1]" r="9" />
        </g>

        <!-- 身体 + 肚皮 + 花纹（裁到身体椭圆内） -->
        <ellipse :cx="body.cx" :cy="body.cy" :rx="body.rx" :ry="body.ry" :fill="p.body" />
        <g :clip-path="bodyClipUrl">
          <ellipse
            cx="100"
            :cy="body.cy + bellyDy"
            :rx="body.rx * 0.64"
            :ry="body.ry * bellyK"
            :fill="p.belly"
          />
          <template v-if="breed === 'calico'">
            <ellipse cx="74" cy="130" rx="20" ry="13" :fill="p.accent" transform="rotate(-18 74 130)" />
            <ellipse cx="126" cy="146" rx="18" ry="12" :fill="p.accent2 ?? p.accent" transform="rotate(15 126 146)" />
          </template>
          <g
            v-if="bodyStripes.length"
            :stroke="p.accent"
            :stroke-width="breed === 'tabby' ? 4.5 : 4"
            stroke-linecap="round"
            fill="none"
          >
            <path v-for="d in bodyStripes" :key="d" :d="d" />
            <g transform="translate(200 0) scale(-1 1)">
              <path v-for="d in bodyStripes" :key="d" :d="d" />
            </g>
          </g>
          <g v-if="breed === 'poodle'" :fill="p.accent" opacity=".22">
            <circle cx="82" cy="126" r="4.5" />
            <circle cx="118" cy="126" r="4.5" />
            <circle cx="100" cy="117" r="4.5" />
          </g>
          <!-- 污渍：两块半透明棕斑 -->
          <g v-if="dirt >= 1" :fill="DIRT" opacity=".45">
            <ellipse cx="80" cy="150" rx="11" ry="7" transform="rotate(-20 80 150)" />
            <ellipse cx="120" cy="132" rx="9" ry="6" transform="rotate(25 120 132)" />
          </g>
        </g>
        <!-- 翅膀（鸟） -->
        <template v-if="isBird">
          <ellipse
            :cx="body.cx - body.rx * 0.65"
            :cy="body.cy"
            rx="9"
            ry="15"
            :fill="p.accent"
            :transform="`rotate(20 ${body.cx - body.rx * 0.65} ${body.cy})`"
          />
          <ellipse
            :cx="body.cx + body.rx * 0.65"
            :cy="body.cy"
            rx="9"
            ry="15"
            :fill="p.accent"
            :transform="`rotate(-20 ${body.cx + body.rx * 0.65} ${body.cy})`"
          />
        </template>
      </g>

      <!-- 头部组：随阶段缩放 -->
      <g :transform="headT">
        <!-- 头顶装饰：鸡冠 / 幼鸭羽冠 / 耳朵——画在头之前，只露出上半部分 -->
        <g v-if="species === 'chicken'" :fill="p.earInner">
          <circle cx="86" cy="42" r="8" />
          <circle cx="100" cy="38" r="10" />
          <circle cx="114" cy="42" r="8" />
        </g>
        <path
          v-else-if="species === 'duck' && stage === 0"
          d="M100 44 L96 32 M100 44 L100 28 M100 44 L104 32"
          :stroke="p.accent"
          stroke-width="4"
          stroke-linecap="round"
          fill="none"
        />
        <template v-else-if="earStyle === 'floppy'">
          <ellipse cx="61" cy="70" rx="13" ry="25" :fill="p.accent" transform="rotate(14 61 70)" />
          <ellipse cx="139" cy="70" rx="13" ry="25" :fill="p.accent" transform="rotate(-14 139 70)" />
        </template>
        <template v-else-if="!isBird">
          <path :d="ears.out[0]" :fill="earOuterL" :stroke="earOuterL" stroke-width="7" stroke-linejoin="round" />
          <path :d="ears.out[1]" :fill="earOuterR" :stroke="earOuterR" stroke-width="7" stroke-linejoin="round" />
          <path :d="ears.inn[0]" :fill="p.earInner" :stroke="p.earInner" stroke-width="4" stroke-linejoin="round" />
          <path :d="ears.inn[1]" :fill="p.earInner" :stroke="p.earInner" stroke-width="4" stroke-linejoin="round" />
        </template>
        <!-- 泰迪头顶卷毛鼓包（身后） -->
        <g v-if="breed === 'poodle'" :fill="p.body">
          <circle v-for="c in POODLE_HEAD_BUMPS" :key="c[0]" :cx="c[0]" :cy="c[1]" r="10" />
        </g>

        <!-- 头 + 花纹（裁到头形内） -->
        <ellipse cx="100" cy="80" :rx="headRx" :ry="headRy" :fill="faceColor" />
        <g :clip-path="headClipUrl">
          <path v-if="breed === 'husky'" d="M56 64 Q80 58 100 70 Q120 58 144 64 L144 40 L56 40 Z" :fill="p.body" />
          <ellipse v-else-if="breed === 'ragdoll'" cx="100" cy="79" rx="26" ry="17" :fill="p.accent" />
          <template v-else-if="breed === 'calico'">
            <path d="M54 70 Q58 40 92 40 Q98 56 88 70 Q70 80 54 70 Z" :fill="p.accent" />
            <path d="M146 70 Q142 40 108 40 Q102 56 112 70 Q130 80 146 70 Z" :fill="p.accent2 ?? p.accent" />
          </template>
          <path v-else-if="breed === 'corgi'" d="M95 40 L105 40 L107 86 Q100 92 93 86 Z" :fill="p.belly" />
          <g
            v-else-if="headStripes.length"
            :stroke="p.accent"
            :stroke-width="breed === 'tabby' ? 4.5 : 4"
            stroke-linecap="round"
            fill="none"
          >
            <path v-for="d in headStripes" :key="d" :d="d" />
          </g>
        </g>
        <!-- 狗：浅色口鼻 -->
        <ellipse v-if="isDog" cx="100" cy="92" rx="13" ry="9" :fill="p.belly" />

        <!-- 眼睛四态：病 >< 、开心 ^^、饿半闭、正常（眨眼）；优先级 病 > 开心 > 饿 -->
        <g v-if="sick" :stroke="eyeColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" fill="none">
          <path d="M81 74 L87.5 78 L81 82" />
          <path d="M119 74 L112.5 78 L119 82" />
        </g>
        <g v-else-if="happy" :stroke="eyeColor" stroke-width="2.2" stroke-linecap="round" fill="none">
          <path d="M80.5 80 Q85 73 89.5 80" />
          <path d="M110.5 80 Q115 73 119.5 80" />
        </g>
        <g v-else class="pet-blink">
          <template v-if="hunger >= 1">
            <path d="M80.5 78 L89.5 78 A4.5 4.5 0 0 1 80.5 78 Z" :fill="eyeColor" />
            <path d="M110.5 78 L119.5 78 A4.5 4.5 0 0 1 110.5 78 Z" :fill="eyeColor" />
            <path d="M79.5 78 H90.5 M109.5 78 H120.5" :stroke="eyeColor" stroke-width="1.4" stroke-linecap="round" />
          </template>
          <template v-else>
            <circle cx="85" cy="78" r="4.5" :fill="eyeColor" />
            <circle cx="115" cy="78" r="4.5" :fill="eyeColor" />
            <circle cx="83.5" cy="76.5" r="1.5" :fill="WHITE" />
            <circle cx="113.5" cy="76.5" r="1.5" :fill="WHITE" />
          </template>
        </g>
        <!-- 腮红 -->
        <g :fill="CHEEK" opacity=".6">
          <ellipse cx="72" cy="92" rx="7.5" ry="4.5" />
          <ellipse cx="128" cy="92" rx="7.5" ry="4.5" />
        </g>

        <!-- 脸：鸡喙 / 鸭嘴 / 猫鼻嘴 + 胡须 / 狗鼻嘴 -->
        <path v-if="species === 'chicken'" d="M100 83 L107 88.5 L100 94 L93 88.5 Z" :fill="p.accent" />
        <template v-else-if="species === 'duck'">
          <ellipse cx="100" cy="89" rx="15" ry="8" :fill="p.earInner" />
          <path d="M88 89.5 H112" :stroke="INK" stroke-width="1.5" stroke-linecap="round" stroke-opacity=".25" />
        </template>
        <template v-else-if="isCat">
          <path d="M96.5 86.5 Q100 85.5 103.5 86.5 Q103 89.5 100 90.5 Q97 89.5 96.5 86.5 Z" :fill="p.earInner" />
          <path
            d="M100 90.5 V93 M100 93 Q96.5 96.5 93.5 93.5 M100 93 Q103.5 96.5 106.5 93.5"
            :stroke="mouthColor"
            stroke-width="1.6"
            stroke-linecap="round"
            fill="none"
          />
          <path
            d="M66 83 L40 79 M66 89 L38 89 M66 95 L40 99 M134 83 L160 79 M134 89 L162 89 M134 95 L160 99"
            :stroke="INK"
            stroke-width="1.3"
            stroke-linecap="round"
            stroke-opacity=".45"
            fill="none"
          />
        </template>
        <template v-else>
          <path d="M95 85.5 Q100 83.5 105 85.5 Q106.5 89 102.5 92 Q100 93.5 97.5 92 Q93.5 89 95 85.5 Z" :fill="INK" />
          <circle cx="97.5" cy="87.5" r="1.3" :fill="WHITE" opacity=".7" />
          <path
            d="M100 93.5 V96 M100 96 Q96.5 99.5 93.5 96.5 M100 96 Q103.5 99.5 106.5 96.5"
            :stroke="INK"
            stroke-width="1.6"
            stroke-linecap="round"
            fill="none"
          />
          <g v-if="breed === 'corgi'" :fill="p.accent">
            <circle cx="84" cy="68" r="2.6" />
            <circle cx="116" cy="68" r="2.6" />
          </g>
        </template>
      </g>

      <!-- 状态叠加层：异味波纹 / 「咕噜…」气泡 / 汗滴 / 爱心 -->
      <g v-if="dirt >= 2" :stroke="DIRT" stroke-width="2.5" stroke-linecap="round" fill="none" opacity=".55">
        <path d="M50 30 q3 -4 0 -8 q-3 -4 0 -8" />
        <path d="M100 18 q3 -3.5 0 -7 q-3 -3.5 0 -7" />
        <path d="M150 30 q3 -4 0 -8 q-3 -4 0 -8" />
      </g>
      <g v-if="hunger >= 2">
        <path d="M152 25 L148 36 L164 25 Z" :fill="WHITE" :stroke="INK" stroke-opacity=".2" stroke-width="1.5" stroke-linejoin="round" />
        <rect x="144" y="2" width="54" height="24" rx="12" :fill="WHITE" :stroke="INK" stroke-opacity=".2" stroke-width="1.5" />
        <text x="171" y="18.5" text-anchor="middle" font-size="12" font-weight="600" :fill="INK">咕噜…</text>
      </g>
      <g v-if="sick" transform="translate(148 60)">
        <path d="M0 -9 C3 -4 6 -1.5 6 2 A6 6 0 1 1 -6 2 C-6 -1.5 -3 -4 0 -9 Z" :fill="DROP" />
        <circle cx="-2" cy="1" r="1.6" :fill="WHITE" opacity=".8" />
      </g>
      <g v-if="happy">
        <g v-for="h in HEARTS" :key="h.x" :transform="`translate(${h.x} ${h.y}) scale(${h.s})`">
          <path class="pet-heart" :style="{ animationDelay: h.d }" :d="HEART_PATH" :fill="HEART" />
        </g>
      </g>
    </g>
  </svg>
</template>

<style scoped>
/* 呼吸：以脚底为轴上下轻微拉伸；眨眼 / 爱心以自身包围盒中心为轴 */
.pet-sprite {
  display: block;
}
.pet-breath {
  transform-box: view-box;
  transform-origin: 100px 176px;
  animation: pet-breath 3s ease-in-out infinite;
}
.pet-blink {
  transform-box: fill-box;
  transform-origin: center;
  animation: pet-blink 4s infinite;
}
.pet-heart {
  transform-box: fill-box;
  transform-origin: center;
  animation: pet-heart 1.5s ease-out infinite;
}
@keyframes pet-breath {
  0%,
  100% {
    transform: scaleY(1);
  }
  50% {
    transform: scaleY(1.03);
  }
}
@keyframes pet-blink {
  0%,
  93%,
  98%,
  100% {
    transform: scaleY(1);
  }
  95%,
  96% {
    transform: scaleY(0.1);
  }
}
@keyframes pet-heart {
  0% {
    transform: translateY(6px) scale(0.5);
    opacity: 0;
  }
  25% {
    opacity: 1;
  }
  100% {
    transform: translateY(-14px) scale(1);
    opacity: 0;
  }
}
</style>
