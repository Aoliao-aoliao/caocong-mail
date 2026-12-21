-- Personal image-host API keys are encrypted with AES-GCM. The ciphertext can
-- exceed the old VARCHAR(255) column even when the original key fits, so keep
-- the encrypted envelope in an unrestricted text column.
ALTER TABLE users
    ALTER COLUMN image_host_api_key TYPE TEXT;
