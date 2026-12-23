-- 0157: how often each dashboard page is opened (internal/api/page_views.go).
-- One row per route pattern and local day, so a page nobody opens can be told
-- from a page nobody measured. The page is one of a fixed list of patterns
-- ("/p/:slug/plans/:plan"), never an address: no slug, id, query or content.
-- Rollback: DROP TABLE page_views; nothing references it.
CREATE TABLE page_views (
  page  TEXT NOT NULL,
  day   TEXT NOT NULL,
  count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (page, day)
) WITHOUT ROWID;
