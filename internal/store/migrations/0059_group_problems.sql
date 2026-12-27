-- The last time that a provider's groups couldn't be used at a sign-in. It doesn't
-- say whose sign-in it was.
CREATE TABLE group_problems (
    provider text PRIMARY KEY,
    problem  text NOT NULL,
    at       timestamptz NOT NULL
);
