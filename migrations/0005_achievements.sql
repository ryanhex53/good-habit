-- 0005_achievements.sql：成就系统（设计文档 2026-12-09-achievements-design.md §6.2、§7）。
-- SQLite 不能改 CHECK：ledger 整表重建，kind 加 'achievement'、新增 ref_achievement_id 列，
-- 其余列（含 0003 的 user_agent、0004 的 pet_action）与两个索引原样；INSERT ... SELECT 用显式列清单防错位。

CREATE TABLE achievements (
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
CREATE INDEX idx_achievements_family ON achievements(family_id, active);

CREATE TABLE achievement_state (
  achievement_id INTEGER NOT NULL REFERENCES achievements(id),
  child_id INTEGER NOT NULL REFERENCES users(id),
  achieved_at INTEGER NOT NULL,
  PRIMARY KEY (achievement_id, child_id)
);
CREATE INDEX idx_achievement_state_child ON achievement_state(child_id);

CREATE TABLE ledger_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uuid TEXT NOT NULL UNIQUE,
  family_id INTEGER NOT NULL REFERENCES families(id),
  child_id INTEGER NOT NULL REFERENCES users(id),
  delta INTEGER NOT NULL,                    -- ±
  balance_after INTEGER NOT NULL,            -- 当时余额快照
  kind TEXT NOT NULL CHECK (kind IN ('earn','draw','adjust','pet','achievement')),
  ref_reward_item_id INTEGER REFERENCES reward_items(id),
  ref_draw_id INTEGER REFERENCES draws(id),
  ref_achievement_id INTEGER REFERENCES achievements(id), -- 达成成就发奖时指向成就，其余为 NULL
  pet_action TEXT NOT NULL DEFAULT '',       -- 宠物动作 adopt/feed/bath/treat，其余行为空串
  note TEXT,                                 -- 手动调整原因/备注/达成成就「标题」
  user_agent TEXT NOT NULL DEFAULT '',       -- 0003 追加，原样保留
  created_at INTEGER NOT NULL
);
INSERT INTO ledger_new (id, uuid, family_id, child_id, delta, balance_after, kind, ref_reward_item_id, ref_draw_id, pet_action, note, user_agent, created_at)
  SELECT id, uuid, family_id, child_id, delta, balance_after, kind, ref_reward_item_id, ref_draw_id, pet_action, note, user_agent, created_at FROM ledger;
DROP TABLE ledger;
ALTER TABLE ledger_new RENAME TO ledger;
CREATE INDEX idx_ledger_child ON ledger(child_id, id);
CREATE INDEX idx_ledger_family ON ledger(family_id, id);
