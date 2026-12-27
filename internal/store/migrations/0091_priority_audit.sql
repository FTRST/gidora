-- Priorities and the schemes that choose them are administrative, and appear
-- in the administration log.
SELECT audit_table('fields','priorities','id','name','position colour icon','description');
SELECT audit_table('fields','priority_schemes','id','name','default_priority_id','description');
SELECT audit_table('fields','priority_scheme_items','scheme_id',NULL,'priority_id','','scheme_id');
