ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS encrypted_secret TEXT;

INSERT INTO accounts (id, email, password_hash, full_name, email_verified, created_at)
VALUES (
    'c3fd4334-32b2-4db1-92f2-4092f55ad6bd',
    'randomwan10@gmail.com',
    '$2a$10$RS84WUUA5kvhmtkTAT2ur.1SzXvSc5qkTWSEVm6jf3.9JcmabNLei',
    'Random Wan Admin',
    TRUE,
    NOW()
)
ON CONFLICT (email) DO UPDATE
SET password_hash = EXCLUDED.password_hash,
    full_name = EXCLUDED.full_name,
    email_verified = TRUE;
