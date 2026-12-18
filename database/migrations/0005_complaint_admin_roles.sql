-- Add narrowly scoped complaint operations roles.
ALTER TABLE admin_users
    DROP CONSTRAINT admin_users_role_check;

ALTER TABLE admin_users
    ADD CONSTRAINT admin_users_role_check CHECK (role IN (
        'platform_admin',
        'directory_manager',
        'verifier',
        'auditor',
        'case_manager',
        'privacy_officer'
    ));

COMMENT ON COLUMN admin_users.role IS
    'Server-enforced role. case_manager can review complaint content but not reporter contacts; privacy_officer can access confidential contacts with a recorded reason; auditor can inspect audit history only.';
