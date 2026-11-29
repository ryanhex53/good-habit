package pets

import "testing"

// numProfileDiff 统计 p 与默认档案不同的字段数（每个性格应恰好 1 个）。
func numProfileDiff(p Profile) int {
	d := DefaultProfile()
	n := 0
	for _, pair := range [][2]int64{
		{d.FeedGain, p.FeedGain},
		{d.PassiveMs, p.PassiveMs},
		{d.SatietyDecayMs, p.SatietyDecayMs},
		{d.CleanDecayMs, p.CleanDecayMs},
		{d.SickGraceMs, p.SickGraceMs},
		{d.CareGrowth, p.CareGrowth},
	} {
		if pair[0] != pair[1] {
			n++
		}
	}
	return n
}

func TestCatalogShape(t *testing.T) {
	sps := Catalog()
	if len(sps) != 4 {
		t.Fatalf("物种数 = %d, 期望 4", len(sps))
	}
	wantKeys := []string{"chicken", "duck", "cat", "dog"}
	wantBreedNums := map[string]int{"chicken": 1, "duck": 1, "cat": 5, "dog": 5}
	seenSpecies := map[string]bool{}
	for i, sp := range sps {
		if sp.Key != wantKeys[i] {
			t.Fatalf("物种顺序[%d] = %q, 期望 %q", i, sp.Key, wantKeys[i])
		}
		if seenSpecies[sp.Key] {
			t.Fatalf("物种 key 重复: %q", sp.Key)
		}
		seenSpecies[sp.Key] = true
		if len(sp.Breeds) != wantBreedNums[sp.Key] {
			t.Fatalf("%s 品种数 = %d, 期望 %d", sp.Key, len(sp.Breeds), wantBreedNums[sp.Key])
		}
		seenBreed := map[string]bool{}
		wantVK := []string{"common", "rare", "ultra"}
		for _, br := range sp.Breeds {
			if seenBreed[br.Key] {
				t.Fatalf("%s 品种 key 重复: %q", sp.Key, br.Key)
			}
			seenBreed[br.Key] = true
			if len(br.Variants) != 3 {
				t.Fatalf("%s/%s 毛色数 = %d, 期望 3", sp.Key, br.Key, len(br.Variants))
			}
			for j, v := range br.Variants {
				if v.Key != wantVK[j] {
					t.Fatalf("%s/%s 毛色顺序[%d] = %q, 期望 %q", sp.Key, br.Key, j, v.Key, wantVK[j])
				}
				if v.Rarity != j {
					t.Fatalf("%s/%s/%s Rarity = %d, 期望 %d", sp.Key, br.Key, v.Key, v.Rarity, j)
				}
			}
		}
	}

	if len(personalities) != 6 {
		t.Fatalf("性格数 = %d, 期望 6", len(personalities))
	}
	seenP := map[string]bool{}
	for _, p := range personalities {
		if seenP[p.Key] {
			t.Fatalf("性格 key 重复: %q", p.Key)
		}
		seenP[p.Key] = true
		if n := numProfileDiff(p.Profile); n != 1 {
			t.Fatalf("性格 %s 与默认档案差异字段数 = %d, 期望恰好 1", p.Key, n)
		}
	}
}

func TestPersonalityProfiles(t *testing.T) {
	cases := []struct {
		key  string
		get  func(Profile) int64
		want int64
	}{
		{"glutton", func(p Profile) int64 { return p.FeedGain }, 60},
		{"lively", func(p Profile) int64 { return p.PassiveMs }, 5_400_000},
		{"tidy", func(p Profile) int64 { return p.CleanDecayMs }, 345_600_000},
		{"tough", func(p Profile) int64 { return p.SickGraceMs }, 86_400_000},
		{"clingy", func(p Profile) int64 { return p.CareGrowth }, 2},
		{"calm", func(p Profile) int64 { return p.SatietyDecayMs }, 230_400_000},
	}
	for _, c := range cases {
		p, ok := PersonalityByKey(c.key)
		if !ok {
			t.Fatalf("性格 %q 不存在", c.key)
		}
		if got := c.get(p.Profile); got != c.want {
			t.Fatalf("%s = %d, 期望 %d", c.key, got, c.want)
		}
	}
}

func TestDrawDistribution(t *testing.T) {
	br, ok := BreedByKey("dog", "shiba")
	if !ok {
		t.Fatal("柴犬不存在")
	}
	counts := map[string]int{}
	for i := 0; i < 10_000; i++ {
		counts[DrawVariant(br).Key]++
	}
	if counts["ultra"] < 350 || counts["ultra"] > 650 {
		t.Fatalf("ultra = %d, 期望 [350, 650]", counts["ultra"])
	}
	if counts["rare"] < 2000 || counts["rare"] > 3000 {
		t.Fatalf("rare = %d, 期望 [2000, 3000]", counts["rare"])
	}
	if counts["common"] < 6350 || counts["common"] > 7650 {
		t.Fatalf("common = %d, 期望 [6350, 7650]", counts["common"])
	}

	cat, ok := SpeciesByKey("cat")
	if !ok {
		t.Fatal("小猫不存在")
	}
	seenBreeds := map[string]bool{}
	for i := 0; i < 300; i++ {
		seenBreeds[DrawBreed(cat).Key] = true
	}
	if len(seenBreeds) != len(cat.Breeds) {
		t.Fatalf("300 次抽猫品种只出现 %d 种, 期望 %d", len(seenBreeds), len(cat.Breeds))
	}

	seenP := map[string]bool{}
	for i := 0; i < 300; i++ {
		seenP[DrawPersonality().Key] = true
	}
	if len(seenP) != len(personalities) {
		t.Fatalf("300 次抽性格只出现 %d 种, 期望 %d", len(seenP), len(personalities))
	}
}

func TestValidateName(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"  小白  ", "小白", true},
		{"", "", false},
		{"   ", "", false},
		{"一二三四五六七八", "一二三四五六七八", true},
		{"一二三四五六七八九", "一二三四五六七八九", false},
		{"a\x00b", "a\x00b", false},
		{"🐶🐶", "🐶🐶", true},
		// 9 个 emoji 码点 > 8（emoji 按码点计 1）
		{"🐶🐶🐶🐶🐶🐶🐶🐶🐶", "🐶🐶🐶🐶🐶🐶🐶🐶🐶", false},
	}
	for _, c := range cases {
		got, ok := ValidateName(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("ValidateName(%q) = (%q, %v), 期望 (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestRarityName(t *testing.T) {
	cases := []struct {
		r    int
		want string
	}{{0, "普通"}, {1, "稀有"}, {2, "超稀有"}}
	for _, c := range cases {
		if got := RarityName(c.r); got != c.want {
			t.Fatalf("RarityName(%d) = %q, 期望 %q", c.r, got, c.want)
		}
	}
}
