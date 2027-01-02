CREATE TABLE IF NOT EXISTS medals (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(24) NOT NULL,
    icon VARCHAR(12) NOT NULL,
    minutes INTEGER NOT NULL UNIQUE CHECK (minutes >= 0),
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE
);

INSERT INTO medals (name, icon, minutes) VALUES
    ('初次见面', '🌱', 0),
    ('小坐片刻', '☕', 10),
    ('一月之交', '🌙', 43200),
    ('一周年', '🏅', 525600)
ON CONFLICT (minutes) DO NOTHING;

-- 游客记录可能早于注册很久。无论通过邮箱、第三方登录还是后台转正，都从转正时间开始。
ALTER TABLE users ADD COLUMN IF NOT EXISTS registered_at TIMESTAMPTZ;
CREATE OR REPLACE FUNCTION mark_guest_registration() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.registered_at := NOW();
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS trg_guest_registration ON users;
CREATE TRIGGER trg_guest_registration BEFORE UPDATE OF role ON users
    FOR EACH ROW WHEN (OLD.role = 'guest' AND NEW.role <> 'guest')
    EXECUTE FUNCTION mark_guest_registration();

-- 按注册时长计算全部已达成的阶段，老账号和历史评论也会自动获得新增勋章。
CREATE OR REPLACE VIEW user_medals AS
SELECT u.id AS user_id, m.id, m.name, m.icon, m.minutes, m.is_enabled
FROM users u JOIN medals m ON COALESCE(u.registered_at, u.created_at) + make_interval(mins => m.minutes) <= NOW()
WHERE u.deleted_at IS NULL AND u.is_enabled AND u.role <> 'guest' AND m.is_enabled;
