-- 0006_adopted_pets.sql：成就条件类型加「领养宠物」（adopted_pets，设计文档 2026-12-09-achievements-design.md §6.2、§7）。
-- 0005 已经应用，已应用的迁移不回改；SQLite 又不能改 CHECK，所以 achievements 整表重建：
-- 列与索引和 0005 逐字一致，只有 condition_type 的 CHECK 多一个 'adopted_pets'。
-- id 原样搬运：achievement_state.achievement_id 与 ledger.ref_achievement_id 按名字引用本表，重建后仍指向同一行。
-- 已知限制：2026-12-10 的中间版本有过一个同版本号的 0006（跨物种类型，后并入 0005）；
-- schema_migrations 里已记录版本 6 的库会跳过本迁移（迁移器只按版本号判断），这类库需重建。

CREATE TABLE achievements_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  family_id INTEGER NOT NULL REFERENCES families(id),
  title TEXT NOT NULL,
  condition_type TEXT NOT NULL CHECK (condition_type IN
    ('item_count','adult_pets','adopted_pets','total_earn_points','collection_adult','collection_adopted',
     'species_collection_adult','species_collection_adopted')),
  condition_value INTEGER NOT NULL CHECK (condition_value > 0),
  ref_reward_item_id INTEGER REFERENCES reward_items(id),  -- 仅 item_count
  ref_species TEXT CHECK (ref_species IS NULL OR ref_species IN ('chicken','duck','cat','dog')), -- 仅 collection_*
  reward_points INTEGER NOT NULL CHECK (reward_points > 0),
  active INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);
INSERT INTO achievements_new (id, family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, active, created_at)
  SELECT id, family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, active, created_at FROM achievements;
DROP TABLE achievements;
ALTER TABLE achievements_new RENAME TO achievements;
CREATE INDEX idx_achievements_family ON achievements(family_id, active);
