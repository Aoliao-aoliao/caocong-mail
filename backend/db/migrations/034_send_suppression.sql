-- Outbound recipient suppression list.
--
-- When delivery to a recipient fails repeatedly the address is suppressed so the
-- SMTP submission path stops re-dialing the dead MX and instead bounces the
-- message (DSN) back to the sender. This prevents retry storms (e.g. a forum
-- like Discourse endlessly re-sending notifications to invalid signup addresses).

CREATE TABLE IF NOT EXISTS send_suppressions (
    address            TEXT PRIMARY KEY,
    failure_count      INTEGER     NOT NULL DEFAULT 0,
    last_error         TEXT,
    first_failed_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_failed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    suppressed_until   TIMESTAMPTZ,
    -- when a bounce DSN was first emitted for this address; gates the bounce so a
    -- dead address is bounced once, not on every subsequent retry.
    bounce_notified_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_send_suppressions_until
    ON send_suppressions (suppressed_until);

-- Seed from history: any address that has failed at least 5 times and has never
-- once been delivered is treated as dead and suppressed immediately, so the
-- current storm stops without waiting for the threshold to be re-reached.
INSERT INTO send_suppressions (address, failure_count, last_error, first_failed_at, last_failed_at, suppressed_until)
SELECT t.addr, t.fails, t.last_err, t.first_fail, t.last_fail, now() + interval '7 days'
FROM (
    SELECT lower(trim(to_addr))                                  AS addr,
           count(*) FILTER (WHERE status = 'failed')             AS fails,
           count(*) FILTER (WHERE status = 'sent')               AS oks,
           min(created_at) FILTER (WHERE status = 'failed')      AS first_fail,
           max(created_at) FILTER (WHERE status = 'failed')      AS last_fail,
           (array_agg(message ORDER BY created_at DESC)
              FILTER (WHERE status = 'failed'))[1]               AS last_err
    FROM send_logs
    WHERE to_addr IS NOT NULL AND trim(to_addr) <> ''
    GROUP BY lower(trim(to_addr))
) t
WHERE t.fails >= 5 AND t.oks = 0
ON CONFLICT (address) DO NOTHING;
