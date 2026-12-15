-- 0007_account_ux.sql：家长 PIN、共享设备会话降权与设备信息、账单操作人归属。
ALTER TABLE families ADD COLUMN parent_pin_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN owner_user_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN user_agent TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN last_seen_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ledger ADD COLUMN actor_user_id INTEGER NOT NULL DEFAULT 0;
