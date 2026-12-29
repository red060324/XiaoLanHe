-- Contains only pseudonymous per-day counters. The application removes
-- expired rows in small batches, with a grace period at local midnight.
CREATE TABLE ai_quota_daily (
    quota_day DATE NOT NULL,
    kind SMALLINT NOT NULL CHECK (kind IN (1, 2, 3)),
    subject_digest BYTEA NOT NULL CHECK (octet_length(subject_digest) = 32),
    minute_of_day SMALLINT NOT NULL CHECK (minute_of_day BETWEEN 0 AND 1439),
    minute_used INTEGER NOT NULL CHECK (minute_used > 0),
    day_used INTEGER NOT NULL CHECK (day_used >= minute_used),
    PRIMARY KEY (quota_day, kind, subject_digest)
);
