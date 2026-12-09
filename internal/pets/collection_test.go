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
