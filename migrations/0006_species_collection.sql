-- 0006_species_collection.sql：成就新增跨物种「集齐 N 个物种」两类条件（设计文档 D13、§7）。
-- SQLite 不能改 CHECK：achievements 整表重建，condition_type 清单扩容；
-- 其余列与索引原样，INSERT ... SELECT 用显式列清单防错位。

CREATE TABLE achievements_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  family_id INTEGER NOT NULL REFERENCES families(id),
  title TEXT NOT NULL,
  condition_type TEXT NOT NULL CHECK (condition_type IN
    ('item_count','adult_pets','total_earn_points','collection_adult','collection_adopted',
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
