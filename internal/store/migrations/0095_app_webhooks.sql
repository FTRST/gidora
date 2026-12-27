ALTER TABLE webhooks
    ADD COLUMN grant_id bigint REFERENCES oauth_grants ON DELETE CASCADE,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN field_ids text[],
    ADD COLUMN property_keys text[],
    ADD CHECK ((grant_id IS NULL) = (expires_at IS NULL));
CREATE INDEX webhooks_grant ON webhooks(grant_id) WHERE grant_id IS NOT NULL;
ALTER TABLE webhook_events ADD COLUMN property_key text;
ALTER TABLE webhook_deliveries ADD COLUMN property_key text;

SELECT audit_table('webhooks','webhooks','id','name','owner active events stopped expires_at','secret jql field_ids property_keys grant_id');

-- Never extend a grant by delivering an event.
CREATE VIEW webhook_grants AS
    SELECT g.id, g.client, g.account_id
    FROM oauth_grants g JOIN users u USING (account_id) JOIN oauth_apps a ON a.id = g.client
    WHERE u.active AND a.active AND g.touched > statement_timestamp() - interval '90 days'
      AND g.scopes @> ARRAY['read:jira-work','manage:jira-webhook']
      AND a.scopes @> ARRAY['read:jira-work','manage:jira-webhook'];

CREATE VIEW live_app_webhooks AS
    SELECT w.id, w.grant_id, g.client FROM webhooks w JOIN webhook_grants g
      ON g.id = w.grant_id AND g.account_id = w.owner
    WHERE w.active AND w.expires_at > statement_timestamp();
