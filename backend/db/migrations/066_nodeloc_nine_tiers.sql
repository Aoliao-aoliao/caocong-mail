-- NodeLoc moved from five to nine trust levels on 2026-12-01:
--   old: TL0 青铜, TL1 白银, TL2 黄金, TL3 钻石, TL4 王者
--   new: TL0 青铜, TL1 白银, TL2 黄金, TL3 铂金 (new), TL4 钻石, TL5 王者,
--        TL6 无双, TL7 荣耀, TL8 传奇
-- Re-key the stored policy so every tier keeps the quota the administrator
-- chose for it: 钻石 moves from tl3 to tl4, 王者 from tl4 to tl5 (and the new
-- tiers above it inherit 王者's quota), and the new 铂金 starts at 黄金's quota.
-- Runs once: a policy that already has a tl5 mapping is left untouched.
UPDATE settings
SET value = jsonb_set(
        jsonb_set(
            value,
            '{mappings}',
            jsonb_build_object(
                'tl0', COALESCE(value #> '{mappings,tl0}', '0'::jsonb),
                'tl1', COALESCE(value #> '{mappings,tl1}', '1'::jsonb),
                'tl2', COALESCE(value #> '{mappings,tl2}', '2'::jsonb),
                'tl3', COALESCE(value #> '{mappings,tl2}', '2'::jsonb),
                'tl4', COALESCE(value #> '{mappings,tl3}', '3'::jsonb),
                'tl5', COALESCE(value #> '{mappings,tl4}', '4'::jsonb),
                'tl6', COALESCE(value #> '{mappings,tl4}', '4'::jsonb),
                'tl7', COALESCE(value #> '{mappings,tl4}', '4'::jsonb),
                'tl8', COALESCE(value #> '{mappings,tl4}', '4'::jsonb)
            )
        ),
        '{min_external_level}',
        to_jsonb(CASE lower(COALESCE(value ->> 'min_external_level', ''))
            WHEN 'tl3' THEN 'tl4'
            WHEN 'tl4' THEN 'tl5'
            ELSE COALESCE(value ->> 'min_external_level', '')
        END)
    ),
    updated_at = NOW()
WHERE key = 'external_level_policy'
  AND jsonb_typeof(value) = 'object'
  AND NOT (COALESCE(value -> 'mappings', '{}'::jsonb) ? 'tl5');
