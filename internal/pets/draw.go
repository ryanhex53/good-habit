// 领养保底抽取（设计文档 D12 / §4.6 / §6.7）：某物种图鉴没集齐前，不出该孩子已有的
// 「品种·毛色」格；集齐后恢复完全随机。纯函数，随机沿用 randIndex（crypto/rand 拒绝采样）。

package pets

// cellTierWeights 毛色档位抽取权重，按下标对应 Rarity 0 普通 / 1 稀有 / 2 超稀有
// （70 / 25 / 5，取值来自原 DrawVariant 的 roll 区间）。
var cellTierWeights = [3]int64{70, 25, 5}

// CellKey 一只宠物所在的图鉴格："品种|毛色"。
func CellKey(st State) string {
	return st.Breed + "|" + st.Variant
}

// CellCounts 统计 pets 里属于 sp 这一个物种的各格数量（键同 CellKey）。
func CellCounts(sp Species, pets []State) map[string]int {
	counts := map[string]int{}
	for _, st := range pets {
		if st.Species != sp.Key {
			continue
		}
		counts[CellKey(st)]++
	}
	return counts
}

// CellWeights 按目录顺序（品种 × 毛色）返回各格抽取权重：该物种还有没领养过的格子时，
// 没领养的格权重 = 毛色档位权重（70 / 25 / 5）、已领养的为 0；
// 全部领养过（或没有任何记录）时一律按档位权重。品种等概率已折算进每格权重。
func CellWeights(sp Species, ownedCount map[string]int) []int64 {
	total := SpeciesTotal(sp.Key)
	owned := 0
	for _, br := range sp.Breeds {
		for _, v := range br.Variants {
			if ownedCount[br.Key+"|"+v.Key] > 0 {
				owned++
			}
		}
	}
	w := make([]int64, 0, total)
	for _, br := range sp.Breeds {
		for _, v := range br.Variants {
			weight := cellTierWeights[v.Rarity]
			if owned < total && ownedCount[br.Key+"|"+v.Key] > 0 {
				weight = 0
			}
			w = append(w, weight)
		}
	}
	return w
}

// DrawCell 按权重抽一格（crypto/rand 拒绝采样，沿用 randIndex）；权重全 0 时 ok=false。
func DrawCell(sp Species, weights []int64) (Breed, Variant, bool) {
	total := 0
	for _, w := range weights {
		if w > 0 {
			total += int(w)
		}
	}
	if total <= 0 {
		return Breed{}, Variant{}, false
	}
	roll := randIndex(total)
	idx := 0
	for _, br := range sp.Breeds {
		for _, v := range br.Variants {
			if idx < len(weights) {
				roll -= int(weights[idx])
				if roll < 0 {
					return br, v, true
				}
			}
			idx++
		}
	}
	return Breed{}, Variant{}, false
}
