-- Migration 002: Add image_host_api_key to Users
ALTER TABLE users ADD COLUMN image_host_api_key VARCHAR(255);
