-- Creates a test admin account.
-- username: sathsawariTesting
-- password: Sathsawari@admin.2026_  (bcrypt hash below, cost 10, matches pkgs/utils.HashPassword)
--
-- Admins have no mobile number and sign in by username (services/admin/helper.go:getAdmin),
-- so this fills the same three tables services/user/helper.go:createAccountWithRole does:
-- users, user_roles, admin_profiles.

WITH new_user AS (
    INSERT INTO users (id, mobile, name, gender, password, status, created_at, updated_at)
    VALUES (
        gen_random_uuid()::text,
        NULL,
        'Sathsawari Testing',
        '',
        '$2a$10$572Jyj80xZrchBvq86h4e.cXuVoMnIepe7NM/Isw1xEmWRa9drqcS',
        'active',
        now(),
        now()
    )
    RETURNING id
),
new_role AS (
    INSERT INTO user_roles (id, user_id, role, status, created_at, updated_at)
    SELECT gen_random_uuid()::text, id, 'admin', 'active', now(), now()
    FROM new_user
    RETURNING user_id
)
INSERT INTO admin_profiles (user_id, username, created_at, updated_at)
SELECT id, 'sathsawariTesting', now(), now()
FROM new_user
RETURNING user_id;
