-- Which groups at the identity provider fill which groups here. A group in this
-- table is managed by the provider: nobody changes its members by hand.
CREATE TABLE provider_groups (
    provider_group text NOT NULL CHECK (length(provider_group) BETWEEN 1 AND 255),
    group_id       uuid NOT NULL REFERENCES groups ON DELETE CASCADE,
    PRIMARY KEY (provider_group, group_id)
);
CREATE INDEX provider_groups_group ON provider_groups (group_id);

-- Groups at the provider whose members are server administrators.
ALTER TABLE sign_in_settings ADD COLUMN administrator_groups text[] NOT NULL DEFAULT '{}';
