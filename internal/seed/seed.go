// Package seed 提供一键导入的引导种子数据（设计文档附录 A 原文）。
package seed

import "good-habit/internal/store"

// Data 返回默认积分项（11 项）与转盘奖品（3 项）。
func Data() (items []store.RewardItem, prizes []store.Prize) {
	items = []store.RewardItem{
		{Title: "托管课写完作业", Points: 7},
		{Title: "上喜课经过审核", Points: 5},
		{Title: "额外作业", Points: 10},
		{Title: "被老师表扬", Points: 5},
		{Title: "考试单科第一", Points: 10},
		{Title: "1个鸡蛋", Points: 5},
		{Title: "1盒牛奶", Points: 5},
		{Title: "720完成起床", Points: 5},
		{Title: "早读10分钟", Points: 5},
		{Title: "945上床睡觉", Points: 5},
		{Title: "背诵1篇英语短文", Points: 5},
	}
	prizes = []store.Prize{
		{Name: "水果糖1颗", Emoji: "🍬"},
		{Name: "巧克力1颗", Emoji: "🍫"},
		{Name: "自选零食1袋", Emoji: "🥨"},
	}
	return items, prizes
}

// SeedAchievement 是引导默认导入的成就定义。
type SeedAchievement struct {
	Title              string
	ConditionType      string
	ConditionValue     int64
	RefRewardItemTitle string // 仅 item_count：按本次导入积分项标题匹配 ID
	RefSpecies         string // 仅 collection_*：空串存 NULL
	RewardPoints       int64
}

// Achievements 返回默认成就（8 项：累计得分、早起/早睡/作业习惯次数、领养与养成年宠物）。
func Achievements() []SeedAchievement {
	return []SeedAchievement{
		{Title: "初次攒分", ConditionType: "total_earn_points", ConditionValue: 50, RewardPoints: 10},
		{Title: "积分小富翁", ConditionType: "total_earn_points", ConditionValue: 200, RewardPoints: 20},
		{Title: "习惯小达人", ConditionType: "total_earn_points", ConditionValue: 500, RewardPoints: 50},
		{Title: "早起小标兵", ConditionType: "item_count", ConditionValue: 7, RefRewardItemTitle: "720完成起床", RewardPoints: 15},
		{Title: "早睡小天使", ConditionType: "item_count", ConditionValue: 7, RefRewardItemTitle: "945上床睡觉", RewardPoints: 15},
		{Title: "作业小能手", ConditionType: "item_count", ConditionValue: 10, RefRewardItemTitle: "托管课写完作业", RewardPoints: 20},
		{Title: "初次领养", ConditionType: "adopted_pets", ConditionValue: 1, RewardPoints: 10},
		{Title: "宠物守护者", ConditionType: "adult_pets", ConditionValue: 1, RewardPoints: 25},
	}
}
