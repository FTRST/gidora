-- The dashboard that someone chose for their home page. The choice stays when they
-- lose access, and only counts while they have it.
CREATE TABLE home_dashboards (
    account_id   text PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    dashboard_id bigint NOT NULL REFERENCES dashboards ON DELETE CASCADE
);
CREATE INDEX home_dashboards_dashboard ON home_dashboards (dashboard_id);
