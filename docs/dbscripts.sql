-- Admin Creation Start
--
-- An admin is a user like anybody else: a row in users, a row in user_roles saying
-- they are an admin, and a row in admin_profiles holding the username they sign in
-- with. They are the one kind of account with no mobile number, which is why
-- users.mobile is nullable, and the one role nobody can register for themselves —
-- so this script is how the first one is made.
--
-- Change the id, the username and the password hash before running it. The hash is
-- bcrypt; generate one the same way the application does rather than typing a
-- password in here.
--
-- Safe to run twice: an id or username that already exists is left alone.

INSERT INTO users (
    id,
    mobile,
    name,
    gender,
    password,
    status,
    created_at,
    updated_at
)
VALUES (
    'admin',
    NULL,                       -- an admin signs in by username, not by number
    'twssawari',
    '',
    '$2a$10$vBMOgEfCwRJmzoPYqd6YMu.2QVqEFf3ypvb6ynAC3CYpqNFZmiM6i',
    'active',
    NOW(),
    NOW()
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (
    id,
    user_id,
    role,
    status,
    created_at,
    updated_at
)
VALUES (
    'admin-role',
    'admin',
    'admin',
    'active',
    NOW(),
    NOW()
)
ON CONFLICT (user_id, role) DO NOTHING;

INSERT INTO admin_profiles (
    user_id,
    username,
    created_at,
    updated_at
)
VALUES (
    'admin',
    'twssawari',
    NOW(),
    NOW()
)
ON CONFLICT (user_id) DO NOTHING;

-- Admin Creation End

-- Checking it worked:
--   SELECT u.id, u.status, r.role, r.status, a.username
--   FROM users u
--   JOIN user_roles r ON r.user_id = u.id AND r.role = 'admin'
--   JOIN admin_profiles a ON a.user_id = u.id;
