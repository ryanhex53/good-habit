// Package pets 定义宠物目录（物种 / 品种 / 毛色 / 性格）与领养时的随机抽取、名字校验。
// 纯数据 + 纯函数，不依赖项目内其他包；随机一律 crypto/rand 拒绝采样（与抽奖 pickPrize 同一习惯）。
package pets

import (
	"crypto/rand"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Variant 毛色：Rarity 0 普通 / 1 稀有 / 2 超稀有。
type Variant struct {
	Key    string
	Name   string
	Rarity int
}

// Breed 品种：Variants 恒为 common / rare / ultra 三档（与抽取权重 70/25/5 对应）。
type Breed struct {
	Key      string
	Name     string
	Variants []Variant
}

// Species 物种：chicken / duck / cat / dog。
type Species struct {
	Key    string
	Name   string
	Breeds []Breed
}

// Profile 是宠物结算的全部可调参数（毫秒计时）；性格恰好覆盖其中一个字段。
type Profile struct {
	FeedGain       int64
	PassiveMs      int64
	SatietyDecayMs int64
	CleanDecayMs   int64
	SickGraceMs    int64
	CareGrowth     int64
}

// Personality 性格：只带来好处的数值改档 + 给孩子看的一句话。
type Personality struct {
	Key     string
	Name    string
	Desc    string
	Profile Profile
}

// DefaultProfile 领养默认参数（设计文档 §4.2/§4.3）：投喂 +40 饱食、
// 被动成长每 2h +1、饱食 48h 衰减到 0、清洁 72h、生病宽限 12h、照料无额外成长。
func DefaultProfile() Profile {
	return Profile{
		FeedGain:       40,
		PassiveMs:      7_200_000,
		SatietyDecayMs: 172_800_000,
		CleanDecayMs:   259_200_000,
		SickGraceMs:    43_200_000,
		CareGrowth:     0,
	}
}

// catalog 物种目录（设计文档 §4.1），顺序固定：chicken、duck、cat、dog。
// 每品种毛色恒为三档：common（普通）/ rare（稀有）/ ultra（超稀有）。
var catalog = []Species{
	{
		Key: "chicken", Name: "小鸡",
		Breeds: []Breed{{
			Key: "yellow", Name: "小黄鸡",
			Variants: []Variant{
				{Key: "common", Name: "小黄", Rarity: 0},
				{Key: "rare", Name: "雪白", Rarity: 1},
				{Key: "ultra", Name: "褐冠", Rarity: 2},
			},
		}},
	},
	{
		Key: "duck", Name: "小鸭",
		Breeds: []Breed{{
			Key: "yellow", Name: "小黄鸭",
			Variants: []Variant{
				{Key: "common", Name: "鹅黄", Rarity: 0},
				{Key: "rare", Name: "纯白", Rarity: 1},
				{Key: "ultra", Name: "麻灰", Rarity: 2},
			},
		}},
	},
	{
		Key: "cat", Name: "小猫",
		Breeds: []Breed{
			{
				Key: "orange", Name: "橘猫",
				Variants: []Variant{
					{Key: "common", Name: "橘色", Rarity: 0},
					{Key: "rare", Name: "奶油", Rarity: 1},
					{Key: "ultra", Name: "焦糖", Rarity: 2},
				},
			},
			{
				Key: "tabby", Name: "狸花猫",
				Variants: []Variant{
					{Key: "common", Name: "标准狸花", Rarity: 0},
					{Key: "rare", Name: "银狸花", Rarity: 1},
					{Key: "ultra", Name: "金狸花", Rarity: 2},
				},
			},
			{
				Key: "ragdoll", Name: "布偶猫",
				Variants: []Variant{
					{Key: "common", Name: "海豹重点", Rarity: 0},
					{Key: "rare", Name: "蓝重点", Rarity: 1},
					{Key: "ultra", Name: "火焰重点", Rarity: 2},
				},
			},
			{
				Key: "british", Name: "英短蓝猫",
				Variants: []Variant{
					{Key: "common", Name: "蓝猫", Rarity: 0},
					{Key: "rare", Name: "银渐层", Rarity: 1},
					{Key: "ultra", Name: "乳色", Rarity: 2},
				},
			},
			{
				Key: "calico", Name: "三花猫",
				Variants: []Variant{
					{Key: "common", Name: "三花", Rarity: 0},
					{Key: "rare", Name: "玳瑁", Rarity: 1},
					{Key: "ultra", Name: "蓝乳三花", Rarity: 2},
				},
			},
		},
	},
	{
		Key: "dog", Name: "小狗",
		Breeds: []Breed{
			{
				Key: "shiba", Name: "柴犬",
				Variants: []Variant{
					{Key: "common", Name: "赤柴", Rarity: 0},
					{Key: "rare", Name: "黑柴", Rarity: 1},
					{Key: "ultra", Name: "白柴", Rarity: 2},
				},
			},
			{
				Key: "corgi", Name: "柯基",
				Variants: []Variant{
					{Key: "common", Name: "红白", Rarity: 0},
					{Key: "rare", Name: "三色", Rarity: 1},
					{Key: "ultra", Name: "貂色", Rarity: 2},
				},
			},
			{
				Key: "golden", Name: "金毛",
				Variants: []Variant{
					{Key: "common", Name: "金黄", Rarity: 0},
					{Key: "rare", Name: "奶油", Rarity: 1},
					{Key: "ultra", Name: "枫叶红", Rarity: 2},
				},
			},
			{
				Key: "husky", Name: "哈士奇",
				Variants: []Variant{
					{Key: "common", Name: "黑白", Rarity: 0},
					{Key: "rare", Name: "灰白", Rarity: 1},
					{Key: "ultra", Name: "纯白", Rarity: 2},
				},
			},
			{
				Key: "poodle", Name: "泰迪",
				Variants: []Variant{
					{Key: "common", Name: "棕色", Rarity: 0},
					{Key: "rare", Name: "灰色", Rarity: 1},
					{Key: "ultra", Name: "香槟", Rarity: 2},
				},
			},
		},
	},
}

// profileWith 以 DefaultProfile 为底、仅覆盖 mod 指定的字段，
// 保证每个性格档案除改动项外与其余默认值一致。
func profileWith(mod func(*Profile)) Profile {
	p := DefaultProfile()
	mod(&p)
	return p
}

// personalities 六种性格（领养等概率抽一），目录逐字取设计文档 §4.1。
var personalities = []Personality{
	{Key: "glutton", Name: "贪吃", Desc: "吃得多，一顿顶两顿",
		Profile: profileWith(func(p *Profile) { p.FeedGain = 60 })},
	{Key: "lively", Name: "活泼", Desc: "自己也会长，养大更快",
		Profile: profileWith(func(p *Profile) { p.PassiveMs = 5_400_000 })},
	{Key: "tidy", Name: "爱干净", Desc: "不容易脏，少洗澡",
		Profile: profileWith(func(p *Profile) { p.CleanDecayMs = 345_600_000 })},
	{Key: "tough", Name: "皮实", Desc: "更能扛，不容易病",
		Profile: profileWith(func(p *Profile) { p.SickGraceMs = 86_400_000 })},
	{Key: "clingy", Name: "粘人", Desc: "多陪它，它长得更快",
		Profile: profileWith(func(p *Profile) { p.CareGrowth = 2 })},
	{Key: "calm", Name: "淡定", Desc: "不慌不忙，不容易饿",
		Profile: profileWith(func(p *Profile) { p.SatietyDecayMs = 230_400_000 })},
}

// Catalog 返回全部物种，顺序固定：chicken、duck、cat、dog。
func Catalog() []Species { return catalog }

// SpeciesByKey 按 key 查物种。
func SpeciesByKey(key string) (Species, bool) {
	for _, sp := range catalog {
		if sp.Key == key {
			return sp, true
		}
	}
	return Species{}, false
}

// BreedByKey 在指定物种内按 key 查品种。
func BreedByKey(species, breed string) (Breed, bool) {
	sp, ok := SpeciesByKey(species)
	if !ok {
		return Breed{}, false
	}
	for _, br := range sp.Breeds {
		if br.Key == breed {
			return br, true
		}
	}
	return Breed{}, false
}

// VariantByKey 在指定物种品种内按 key 查毛色。
func VariantByKey(species, breed, variant string) (Variant, bool) {
	br, ok := BreedByKey(species, breed)
	if !ok {
		return Variant{}, false
	}
	for _, v := range br.Variants {
		if v.Key == variant {
			return v, true
		}
	}
	return Variant{}, false
}

// PersonalityByKey 按 key 查性格。
func PersonalityByKey(key string) (Personality, bool) {
	for _, p := range personalities {
		if p.Key == key {
			return p, true
		}
	}
	return Personality{}, false
}

// randIndex 等概率返回 [0, n)：crypto/rand + big.Int 拒绝采样，天然均匀。
// crypto/rand 失败视为不可恢复的环境错误，直接 panic（与抽奖 pickPrize 同一处理）。
func randIndex(n int) int {
	i, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic("pets: crypto/rand 失败: " + err.Error())
	}
	return int(i.Int64())
}

// DrawBreed 等概率抽品种；单品种物种（鸡鸭）直接返回。
func DrawBreed(sp Species) Breed {
	if len(sp.Breeds) == 1 {
		return sp.Breeds[0]
	}
	return sp.Breeds[randIndex(len(sp.Breeds))]
}

// DrawVariant 按权重 70/25/5 抽毛色：roll<70 落 common，<95 落 rare，否则 ultra。
func DrawVariant(br Breed) Variant {
	roll := randIndex(100)
	key := "common"
	switch {
	case roll >= 95:
		key = "ultra"
	case roll >= 70:
		key = "rare"
	}
	for _, v := range br.Variants {
		if v.Key == key {
			return v
		}
	}
	return Variant{}
}

// DrawPersonality 等概率抽性格。
func DrawPersonality() Personality {
	return personalities[randIndex(len(personalities))]
}

// RarityName 稀有度展示名；未知值返回空串。
func RarityName(r int) string {
	switch r {
	case 0:
		return "普通"
	case 1:
		return "稀有"
	case 2:
		return "超稀有"
	default:
		return ""
	}
}

// ValidateName 校验宠物名：去首尾空白后 1–8 个 Unicode 码点，不含控制字符
// （emoji 按码点计 1）。返回修剪后的名字与是否合法。
func ValidateName(s string) (string, bool) {
	name := strings.TrimSpace(s)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 8 {
		return name, false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return name, false
		}
	}
	return name, true
}
