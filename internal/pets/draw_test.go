package pets

import "testing"

func mustSpecies(t *testing.T, key string) Species {
	sp, ok := SpeciesByKey(key)
	if !ok {
		t.Fatalf("物种 %s 不存在", key)
	}
	return sp
}

func TestCellWeights(t *testing.T) {
	cat := mustSpecies(t, "cat")
	// 没有任何记录：15 格全按档位权重
	w := CellWeights(cat, nil)
	if len(w) != 15 {
		t.Fatalf("小猫权重数 = %d, want 15", len(w))
	}
	for b := 0; b < 5; b++ {
		if w[b*3] != 70 || w[b*3+1] != 25 || w[b*3+2] != 5 {
			t.Errorf("品种 %d 的权重 = %v, want [70 25 5]", b, w[b*3:b*3+3])
		}
	}
	// 领养过 orange|common（两只）与 tabby|ultra：这两格为 0，其余不变
	w = CellWeights(cat, map[string]int{"orange|common": 2, "tabby|ultra": 1})
	if w[0] != 0 || w[5] != 0 || w[1] != 25 || w[3] != 70 {
		t.Errorf("部分集齐的权重 = %v", w)
	}
	// 全部领养过：恢复 70 / 25 / 5（Review Focus 5）
	all := map[string]int{}
	for _, br := range cat.Breeds {
		for _, v := range br.Variants {
			all[br.Key+"|"+v.Key] = 1
		}
	}
	w = CellWeights(cat, all)
	if w[0] != 70 || w[14] != 5 {
		t.Errorf("全部集齐后应恢复档位权重: %v", w)
	}
	if len(CellWeights(mustSpecies(t, "chicken"), nil)) != 3 {
		t.Error("小鸡应有 3 格")
	}
}

func TestCellCounts(t *testing.T) {
	cat := mustSpecies(t, "cat")
	list := []State{
		petAt("cat", "orange", "common", 0), petAt("cat", "orange", "common", 0),
		petAt("chicken", "yellow", "ultra", 0),
	}
	got := CellCounts(cat, list)
	if len(got) != 1 || got["orange|common"] != 2 {
		t.Errorf("CellCounts = %v, want {orange|common: 2}", got)
	}
}

func TestDrawCellSkipsOwned(t *testing.T) {
	cat := mustSpecies(t, "cat")
	owned := map[string]int{}
	for _, br := range cat.Breeds {
		for _, v := range br.Variants {
			if br.Key+"|"+v.Key != "orange|ultra" {
				owned[br.Key+"|"+v.Key] = 1
			}
		}
	}
	for i := 0; i < 200; i++ {
		br, v, ok := DrawCell(cat, CellWeights(cat, owned))
		if !ok || br.Key != "orange" || v.Key != "ultra" {
			t.Fatalf("第 %d 抽 = %s|%s ok=%v, want orange|ultra", i, br.Key, v.Key, ok)
		}
	}
}

func TestDrawCellAllOwnedKeepsRarity(t *testing.T) {
	// 没有未领养的格子时仍按 70 / 25 / 5（沿用原 TestDrawDistribution 的区间）
	chicken := mustSpecies(t, "chicken")
	counts := map[string]int{}
	for i := 0; i < 10_000; i++ {
		_, v, ok := DrawCell(chicken, CellWeights(chicken, nil))
		if !ok {
			t.Fatal("DrawCell 不应失败")
		}
		counts[v.Key]++
	}
	if counts["ultra"] < 350 || counts["ultra"] > 650 {
		t.Fatalf("ultra = %d, want [350, 650]", counts["ultra"])
	}
	if counts["rare"] < 2000 || counts["rare"] > 3000 {
		t.Fatalf("rare = %d, want [2000, 3000]", counts["rare"])
	}
}
