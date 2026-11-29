-- 0004_pets.sql：宠物养成 schema（设计文档 2026-11-29-pet-design.md §6.4 / §7）：families 加四项宠物价格、建 pets 表 + 部分唯一索引兜底「一次一只」。
-- SQLite 不能改 CHECK：ledger 整表重建，kind 加 'pet'、新增 pet_action 列，其余列（含 0003 的 user_agent）与两个索引原样；INSERT ... SELECT 用显式列清单防错位。

ALTER TABLE families ADD COLUMN pet_adopt_cost INTEGER NOT NULL DEFAULT 30;
ALTER TABLE families ADD COLUMN pet_feed_cost  INTEGER NOT NULL DEFAULT 3;
ALTER TABLE families ADD COLUMN pet_bath_cost  INTEGER NOT NULL DEFAULT 2;
ALTER TABLE families ADD COLUMN pet_treat_cost INTEGER NOT NULL DEFAULT 5;

CREATE TABLE pets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uuid TEXT NOT NULL UNIQUE,
  family_id INTEGER NOT NULL REFERENCES families(id),
  child_id INTEGER NOT NULL REFERENCES users(id),
  species TEXT NOT NULL CHECK (species IN ('chicken','duck','cat','dog')),
  breed TEXT NOT NULL,
  variant TEXT NOT NULL,                   -- 毛色 key：common / rare / ultra
  personality TEXT NOT NULL,               -- 性格 key（§4.1 六种）
  name TEXT NOT NULL,
  growth INTEGER NOT NULL DEFAULT 0,       -- 锚点时刻的成长值
  satiety INTEGER NOT NULL DEFAULT 80,     -- 锚点时刻的饱食度 0–100
  cleanliness INTEGER NOT NULL DEFAULT 80, -- 锚点时刻的清洁度 0–100
  sick INTEGER NOT NULL DEFAULT 0,         -- 锚点时刻已物化的生病态
  anchor_at INTEGER NOT NULL,              -- 上述数值的锚点（Unix 毫秒）
  adopted_at INTEGER NOT NULL,
  released_at INTEGER,                     -- 非 NULL = 已送去宠物乐园
  created_at INTEGER NOT NULL
);
CREATE UNIQUE INDEX idx_pets_current ON pets(child_id) WHERE released_at IS NULL;
CREATE INDEX idx_pets_child ON pets(child_id, id);

CREATE TABLE ledger_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uuid TEXT NOT NULL UNIQUE,
  family_id INTEGER NOT NULL REFERENCES families(id),
  child_id INTEGER NOT NULL REFERENCES users(id),
  delta INTEGER NOT NULL,                    -- ±
  balance_after INTEGER NOT NULL,            -- 当时余额快照
  kind TEXT NOT NULL CHECK (kind IN ('earn','draw','adjust','pet')),
  ref_reward_item_id INTEGER REFERENCES reward_items(id),
  ref_draw_id INTEGER REFERENCES draws(id),
  pet_action TEXT NOT NULL DEFAULT '',       -- 宠物动作 adopt/feed/bath/treat，其余行为空串
  note TEXT,                                 -- 手动调整原因/备注
  user_agent TEXT NOT NULL DEFAULT '',       -- 0003 追加，原样保留
  created_at INTEGER NOT NULL
);
INSERT INTO ledger_new (id, uuid, family_id, child_id, delta, balance_after, kind, ref_reward_item_id, ref_draw_id, pet_action, note, user_agent, created_at)
  SELECT id, uuid, family_id, child_id, delta, balance_after, kind, ref_reward_item_id, ref_draw_id, '', note, user_agent, created_at FROM ledger;
DROP TABLE ledger;
ALTER TABLE ledger_new RENAME TO ledger;
CREATE INDEX idx_ledger_child ON ledger(child_id, id);
CREATE INDEX idx_ledger_family ON ledger(family_id, id);
