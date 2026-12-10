// 判定纯函数：成年宠物数与图鉴集齐数（设计文档 §6.4）。
// 结算引擎与管理页进度共用同一套度量，保证两处口径一致。

package pets

// AdultCount 此刻已成年（派生阶段 4）的宠物数。
func AdultCount(pets []State, now int64) int {
	n := 0
	for _, st := range pets {
		if Derive(st, now).Stage == 4 {
			n++
		}
	}
	return n
}

// CollectedCount species 下出现过的不同「品种|毛色」格数；adultOnly 时只数至少有一只成年的格。
func CollectedCount(pets []State, species string, adultOnly bool, now int64) int {
	cells := map[string]bool{}
	for _, st := range pets {
		if st.Species != species {
			continue
		}
		if adultOnly && Derive(st, now).Stage != 4 {
			continue
		}
		cells[st.Breed+"|"+st.Variant] = true
	}
	return len(cells)
}

// SpeciesTotal 物种的图鉴格数（品种数 × 每品种毛色数）；未知物种 0。
func SpeciesTotal(species string) int {
	sp, ok := SpeciesByKey(species)
	if !ok {
		return 0
	}
	total := 0
	for _, br := range sp.Breeds {
		total += len(br.Variants)
	}
	return total
}

// FullyCollectedSpecies 目录里图鉴完整（每格至少一只满足口径）的物种数；adultOnly 时只按成年宠物算。
func FullyCollectedSpecies(pets []State, adultOnly bool, now int64) int {
	n := 0
	for _, sp := range Catalog() {
		if CollectedCount(pets, sp.Key, adultOnly, now) >= SpeciesTotal(sp.Key) {
			n++
		}
	}
	return n
}
