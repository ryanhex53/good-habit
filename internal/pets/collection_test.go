package pets

import (
	"fmt"
	"testing"
)

// petAt 造一只锚点在 A、成长值为 growth 的宠物（性格留空 = 默认档案）。
func petAt(species, breed, variant string, growth int64) State {
	st := NewState("u-"+species+breed+variant+fmt.Sprint(growth), species, breed, variant, "", "x", A)
	st.Growth = growth
	return st
}

func TestAdultCount(t *testing.T) {
	list := []State{
		petAt("cat", "orange", "common", 168),
		petAt("dog", "shiba", "common", 167),
		petAt("chicken", "yellow", "common", 0),
	}
	if got := AdultCount(list, A); got != 1 {
		t.Errorf("AdultCount = %d, want 1（成长 ≥168 才算成年）", got)
	}
	if got := AdultCount(nil, A); got != 0 {
		t.Errorf("AdultCount(nil) = %d, want 0", got)
	}
}

func TestCollectedCount(t *testing.T) {
	list := []State{
		petAt("cat", "orange", "common", 0),
		petAt("cat", "orange", "common", 168), // 同一格两只只算一种；有成年的那只，所以这一格算"养到成年"
		petAt("cat", "tabby", "rare", 0),
		petAt("chicken", "yellow", "ultra", 168), // 别的物种不计
	}
	if got := CollectedCount(list, "cat", false, A); got != 2 {
		t.Errorf("领养到即算 = %d, want 2", got)
	}
	if got := CollectedCount(list, "cat", true, A); got != 1 {
		t.Errorf("养到成年 = %d, want 1", got)
	}
	if got := CollectedCount(list, "dog", false, A); got != 0 {
		t.Errorf("没有的物种 = %d, want 0", got)
	}
}

func TestSpeciesTotal(t *testing.T) {
	for species, want := range map[string]int{"chicken": 3, "duck": 3, "cat": 15, "dog": 15, "dragon": 0} {
		if got := SpeciesTotal(species); got != want {
			t.Errorf("SpeciesTotal(%s) = %d, want %d", species, got, want)
		}
	}
}

func TestFullyCollectedSpecies(t *testing.T) {
	full := []State{
		petAt("chicken", "yellow", "common", 0),
		petAt("chicken", "yellow", "rare", 0),
		petAt("chicken", "yellow", "ultra", 0),
		petAt("cat", "orange", "common", 0), // 小猫只集齐 1/15 格
	}
	if got := FullyCollectedSpecies(full, false, A); got != 1 {
		t.Errorf("领养口径 = %d, want 1（小鸡整图鉴 3 格）", got)
	}
	adult := []State{
		petAt("chicken", "yellow", "common", 168),
		petAt("chicken", "yellow", "rare", 168),
		petAt("chicken", "yellow", "ultra", 168),
		petAt("duck", "yellow", "common", 167), // 差一点成年，不算；且只有 1/3 格
	}
	if got := FullyCollectedSpecies(adult, true, A); got != 1 {
		t.Errorf("成年口径 = %d, want 1（小鸭那格 167 不算成年，且本来也只 1/3 格）", got)
	}
	if got := FullyCollectedSpecies(adult, false, A); got != 1 {
		t.Errorf("领养口径（成年列表）= %d, want 1（小鸡完整；小鸭只有 1 格）", got)
	}
	if got := FullyCollectedSpecies(nil, false, A); got != 0 {
		t.Errorf("空列表 = %d, want 0", got)
	}
}
