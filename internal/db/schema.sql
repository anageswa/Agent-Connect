-- AgentLayer schema. Run as a superuser via `agentctl db migrate`. Idempotent.
--
-- Security model
--   * agentlayer_owner (NOLOGIN) owns every object. Applications never connect as it.
--   * ingest_app / query_app are non-superuser, NOBYPASSRLS login roles.
--   * Every tenant table has ROW LEVEL SECURITY ENABLED *and FORCED*; rows are
--     visible only when app.tenant_id is set for the transaction. Unset = no rows.
--   * devices/tenants are not granted to apps at all; device lookup goes through
--     one SECURITY DEFINER function keyed by certificate fingerprint.
--   * ingest_batches is append-only for apps (no UPDATE/DELETE grant): it is the
--     idempotency ledger and the audit trail of every upload.
-- Scale model
--   * records is hash-partitioned by tenant_id (8 partitions now; re-partition or
--     move big tenants to their own database later: a "bridge/silo" tier).

DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agentlayer_owner') THEN
    CREATE ROLE agentlayer_owner NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ingest_app') THEN
    CREATE ROLE ingest_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'query_app') THEN
    CREATE ROLE query_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
  END IF;
END $$;

CREATE SCHEMA IF NOT EXISTS app AUTHORIZATION agentlayer_owner;
REVOKE ALL ON SCHEMA public FROM PUBLIC;

SET ROLE agentlayer_owner;

CREATE TABLE IF NOT EXISTS app.tenants (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.devices (
  id          text PRIMARY KEY CHECK (id ~ '^[a-z0-9][a-z0-9-]{2,62}$'),
  tenant_id   uuid NOT NULL REFERENCES app.tenants(id),
  cert_sha256 text NOT NULL UNIQUE CHECK (cert_sha256 ~ '^[0-9a-f]{64}$'),
  created_at  timestamptz NOT NULL DEFAULT now(),
  revoked_at  timestamptz
);

CREATE TABLE IF NOT EXISTS app.companies (
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  guid         text NOT NULL,
  name         text NOT NULL,
  first_seen   timestamptz NOT NULL DEFAULT now(),
  last_sync_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, guid)
);

CREATE TABLE IF NOT EXISTS app.records (
  tenant_id    uuid   NOT NULL,
  company_guid text   NOT NULL,
  kind         text   NOT NULL CHECK (kind IN ('group','ledger','stockitem','voucher')),
  guid         text   NOT NULL,
  master_id    bigint NOT NULL DEFAULT 0,
  alter_id     bigint NOT NULL,
  data         jsonb  NOT NULL,
  deleted_at   timestamptz,
  synced_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, company_guid, kind, guid)
) PARTITION BY HASH (tenant_id);

DO $$ BEGIN
  FOR i IN 0..7 LOOP
    EXECUTE format('CREATE TABLE IF NOT EXISTS app.records_p%s PARTITION OF app.records FOR VALUES WITH (MODULUS 8, REMAINDER %s)', i, i);
  END LOOP;
END $$;

CREATE INDEX IF NOT EXISTS records_live_by_alter ON app.records (tenant_id, company_guid, kind, alter_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS records_voucher_date ON app.records (tenant_id, company_guid, (data->>'date')) WHERE kind = 'voucher' AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS app.ingest_batches (
  tenant_id       uuid NOT NULL,
  idempotency_key text NOT NULL,
  device_id       text NOT NULL,
  company_guid    text NOT NULL,
  kind            text NOT NULL,
  from_alter_id   bigint NOT NULL,
  to_alter_id     bigint NOT NULL,
  record_count    int NOT NULL,
  accepted        int NOT NULL,
  stale           int NOT NULL,
  tombstoned      int NOT NULL,
  received_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, idempotency_key)
);

-- Row-level security: tenant isolation enforced by the database, not app code.
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['companies','records','ingest_batches'] LOOP
    EXECUTE format('ALTER TABLE app.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE app.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON app.%I', t);
    EXECUTE format($p$CREATE POLICY tenant_isolation ON app.%I
      USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
      WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)$p$, t);
  END LOOP;
END $$;

-- The only path from a certificate to a tenant. Revoked devices return nothing.
CREATE OR REPLACE FUNCTION app.lookup_device(fp text)
RETURNS TABLE (device_id text, tenant_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  SELECT d.id, d.tenant_id FROM app.devices d WHERE d.cert_sha256 = fp AND d.revoked_at IS NULL
$$;

REVOKE ALL ON ALL TABLES IN SCHEMA app FROM ingest_app, query_app;
REVOKE ALL ON FUNCTION app.lookup_device(text) FROM PUBLIC;
GRANT USAGE ON SCHEMA app TO ingest_app, query_app;
GRANT SELECT, INSERT, UPDATE ON app.records, app.companies TO ingest_app;
GRANT SELECT, INSERT ON app.ingest_batches TO ingest_app;           -- append-only
GRANT EXECUTE ON FUNCTION app.lookup_device(text) TO ingest_app;
GRANT SELECT ON app.records, app.companies TO query_app;            -- read-only for the AI query layer

RESET ROLE;

-- ===================== Web app, AI and write-back (v0.2) =====================
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'web_app') THEN
    CREATE ROLE web_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
  END IF;
END $$;

SET ROLE agentlayer_owner;

CREATE TABLE IF NOT EXISTS app.users (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id       uuid NOT NULL REFERENCES app.tenants(id),
  email           text NOT NULL UNIQUE CHECK (email = lower(email)),
  name            text NOT NULL,
  role            text NOT NULL CHECK (role IN ('owner','accountant','viewer')),
  pw_hash         text NOT NULL,
  approver_key_id text UNIQUE,
  approver_spki   text,      -- base64 SPKI of the ECDSA P-256 key held in the owner's browser
  created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.tenant_settings (
  tenant_id             uuid PRIMARY KEY REFERENCES app.tenants(id),
  show_ai_cost          boolean NOT NULL DEFAULT false,   -- off for customers; operators/demos turn it on
  monthly_ai_budget_usd numeric(10,2) NOT NULL DEFAULT 2.00
);

-- Drafted entries. The AI only ever creates rows here; nothing reaches Tally
-- without an owner's signature, which the connector verifies on the Tally PC.
CREATE TABLE IF NOT EXISTS app.drafts (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id       uuid NOT NULL REFERENCES app.tenants(id),
  company_guid    text NOT NULL,
  created_by      uuid NOT NULL REFERENCES app.users(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  source_text     text NOT NULL CHECK (length(source_text) <= 2000),
  voucher         jsonb NOT NULL,
  method          text NOT NULL,            -- rules | ai
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','posted','failed')),
  pending_payload text,                     -- exact bytes the approver signs
  approved_by     uuid REFERENCES app.users(id),
  approved_at     timestamptz,
  signature       text,
  approver_key_id text,
  posted_at       timestamptz,
  tally_result    text,
  CONSTRAINT maker_checker CHECK (approved_by IS NULL OR approved_by <> created_by),
  CONSTRAINT signed_when_approved CHECK (status IN ('pending','rejected') OR (approved_by IS NOT NULL AND signature IS NOT NULL AND pending_payload IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS drafts_by_status ON app.drafts (tenant_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS app.ai_usage (
  id                 bigserial,
  tenant_id          uuid NOT NULL,
  user_id            uuid,
  at                 timestamptz NOT NULL DEFAULT now(),
  tier               text NOT NULL,         -- cache | rules | classifier | agent | extract
  model              text,
  input_tokens       int NOT NULL DEFAULT 0,
  cache_read_tokens  int NOT NULL DEFAULT 0,
  cache_write_tokens int NOT NULL DEFAULT 0,
  output_tokens      int NOT NULL DEFAULT 0,
  usd                numeric(12,6) NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS app.answer_cache (
  tenant_id    uuid NOT NULL,
  cache_key    text NOT NULL,
  data_version text NOT NULL,
  answer       jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, cache_key, data_version)
);

CREATE TABLE IF NOT EXISTS app.audit_events (
  id        bigserial,
  tenant_id uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now(),
  actor     text NOT NULL,
  action    text NOT NULL,
  detail    jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (tenant_id, id)
);

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['users','tenant_settings','drafts','ai_usage','answer_cache','audit_events'] LOOP
    EXECUTE format('ALTER TABLE app.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE app.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON app.%I', t);
    EXECUTE format($p$CREATE POLICY tenant_isolation ON app.%I
      USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
      WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)$p$, t);
  END LOOP;
END $$;

-- Login happens before a tenant is known: one narrow definer function. Because
-- RLS is FORCED (it binds even the owner), the owner role gets a read-only
-- policy on users; no application role is a member of agentlayer_owner.
DROP POLICY IF EXISTS owner_login_lookup ON app.users;
CREATE POLICY owner_login_lookup ON app.users FOR SELECT TO agentlayer_owner USING (true);
CREATE OR REPLACE FUNCTION app.find_user(p_email text)
RETURNS TABLE (id uuid, tenant_id uuid, name text, role text, pw_hash text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  SELECT u.id, u.tenant_id, u.name, u.role, u.pw_hash FROM app.users u WHERE u.email = lower(p_email)
$$;

-- Draft lifecycle rules enforced in the database (defence in depth):
--   * content is frozen once it leaves 'pending'
--   * only an owner of the same tenant with a registered key may approve
--   * web_app may move pending -> approved/rejected; only ingest_app may move approved -> posted/failed
CREATE OR REPLACE FUNCTION app.draft_guard() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = app, pg_temp AS $$
DECLARE r text; k text;
BEGIN
  IF OLD.status <> 'pending' AND (NEW.voucher IS DISTINCT FROM OLD.voucher OR NEW.pending_payload IS DISTINCT FROM OLD.pending_payload
      OR NEW.signature IS DISTINCT FROM OLD.signature OR NEW.approved_by IS DISTINCT FROM OLD.approved_by) THEN
    RAISE EXCEPTION 'draft % is % and can no longer be changed', OLD.id, OLD.status;
  END IF;
  IF NEW.status IS DISTINCT FROM OLD.status THEN
    IF NOT ((OLD.status = 'pending'  AND NEW.status IN ('approved','rejected') AND session_user = 'web_app')
         OR (OLD.status = 'approved' AND NEW.status IN ('posted','failed')     AND session_user = 'ingest_app')) THEN
      RAISE EXCEPTION 'illegal draft transition % -> % by %', OLD.status, NEW.status, session_user;
    END IF;
  END IF;
  IF NEW.status = 'approved' AND OLD.status = 'pending' THEN
    SELECT u.role INTO r FROM app.users u WHERE u.id = NEW.approved_by AND u.tenant_id = NEW.tenant_id;
    -- the signing key must be one of this owner's active approval devices
    SELECT d.key_id INTO k FROM app.approver_devices d
      WHERE d.key_id = NEW.approver_key_id AND d.user_id = NEW.approved_by AND d.tenant_id = NEW.tenant_id AND d.status = 'active';
    IF r IS DISTINCT FROM 'owner' OR k IS NULL THEN
      RAISE EXCEPTION 'approver must be an owner of this tenant using their registered key';
    END IF;
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS draft_guard ON app.drafts;
CREATE TRIGGER draft_guard BEFORE UPDATE ON app.drafts FOR EACH ROW EXECUTE FUNCTION app.draft_guard();

REVOKE ALL ON FUNCTION app.find_user(text) FROM PUBLIC;
GRANT USAGE ON SCHEMA app TO web_app;
GRANT EXECUTE ON FUNCTION app.find_user(text) TO web_app;
GRANT SELECT ON app.records, app.companies, app.ingest_batches, app.tenant_settings TO web_app;
GRANT SELECT (id, tenant_id, email, name, role, approver_key_id, approver_spki, created_at) ON app.users TO web_app;
GRANT UPDATE (approver_key_id, approver_spki) ON app.users TO web_app;
GRANT SELECT, INSERT ON app.drafts TO web_app;
GRANT UPDATE (status, pending_payload, approved_by, approved_at, signature, approver_key_id) ON app.drafts TO web_app;
GRANT SELECT, INSERT ON app.ai_usage, app.audit_events, app.answer_cache TO web_app;
GRANT USAGE ON SEQUENCE app.ai_usage_id_seq, app.audit_events_id_seq TO web_app;
GRANT SELECT ON app.drafts TO ingest_app;
GRANT UPDATE (status, posted_at, tally_result) ON app.drafts TO ingest_app;
GRANT INSERT ON app.audit_events TO ingest_app;
GRANT USAGE ON SEQUENCE app.audit_events_id_seq TO ingest_app;

RESET ROLE;

-- ===================== Parity features (v0.3) =====================
SET ROLE agentlayer_owner;

ALTER TABLE app.users ADD COLUMN IF NOT EXISTS totp_secret_enc text;          -- AES-GCM encrypted, never plaintext
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS totp_enabled boolean NOT NULL DEFAULT false;
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS totp_last_step bigint NOT NULL DEFAULT 0; -- replay protection
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS wa_phone text UNIQUE;           -- E.164 digits, set when linked
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS wa_pending_phone text;
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS wa_code_hash text;
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS wa_code_expires timestamptz;

CREATE TABLE IF NOT EXISTS app.quotes (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  company_guid text NOT NULL,
  number       text NOT NULL,
  party        text NOT NULL,
  doc          jsonb NOT NULL,
  status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open','ordered','cancelled')),
  draft_id     uuid REFERENCES app.drafts(id),
  created_by   uuid NOT NULL REFERENCES app.users(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, company_guid, number)
);

CREATE TABLE IF NOT EXISTS app.share_links (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  company_guid text NOT NULL,
  party        text NOT NULL,
  created_by   uuid NOT NULL REFERENCES app.users(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL,
  revoked      boolean NOT NULL DEFAULT false,
  views        int NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS app.pack_schedules (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  company_guid text NOT NULL,
  pack         text NOT NULL CHECK (pack IN ('mis','dunning','close')),
  frequency    text NOT NULL CHECK (frequency IN ('monthly','weekly')),
  day          int NOT NULL CHECK (day BETWEEN 1 AND 28),  -- day of month, or ISO weekday 1-7 for weekly
  created_by   uuid NOT NULL REFERENCES app.users(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_run_at  timestamptz
);

CREATE TABLE IF NOT EXISTS app.pack_files (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  company_guid text NOT NULL,
  pack         text NOT NULL,
  schedule_id  uuid REFERENCES app.pack_schedules(id) ON DELETE SET NULL,
  filename     text NOT NULL,
  content      bytea NOT NULL CHECK (octet_length(content) < 10485760),
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.api_tokens (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  user_id      uuid NOT NULL REFERENCES app.users(id),
  company_guid text NOT NULL,
  name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
  token_hash   text NOT NULL UNIQUE,              -- sha256; the token itself is shown once and never stored
  created_at   timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL,
  last_used_at timestamptz,
  revoked      boolean NOT NULL DEFAULT false
);

ALTER TABLE app.pack_schedules ADD COLUMN IF NOT EXISTS lang text NOT NULL DEFAULT 'ta' CHECK (lang IN ('en','hi','ta'));

-- WhatsApp message ids already processed (Meta retries deliveries). No tenant data.
CREATE TABLE IF NOT EXISTS app.wa_seen (message_id text PRIMARY KEY, at timestamptz NOT NULL DEFAULT now());

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['quotes','share_links','pack_schedules','pack_files','api_tokens'] LOOP
    EXECUTE format('ALTER TABLE app.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE app.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON app.%I', t);
    EXECUTE format($p$CREATE POLICY tenant_isolation ON app.%I
      USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
      WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)$p$, t);
  END LOOP;
  -- pre-tenant lookups run as the owner through the definer functions below
  FOREACH t IN ARRAY ARRAY['share_links','api_tokens','pack_schedules'] LOOP
    EXECUTE format('DROP POLICY IF EXISTS owner_lookup ON app.%I', t);
    EXECUTE format('CREATE POLICY owner_lookup ON app.%I FOR ALL TO agentlayer_owner USING (true) WITH CHECK (true)', t);
  END LOOP;
END $$;

CREATE OR REPLACE FUNCTION app.share_link(p_id uuid)
RETURNS TABLE (tenant_id uuid, company_guid text, party text, expires_at timestamptz, revoked boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  SELECT s.tenant_id, s.company_guid, s.party, s.expires_at, s.revoked FROM app.share_links s WHERE s.id = p_id
$$;

CREATE OR REPLACE FUNCTION app.api_token(p_hash text)
RETURNS TABLE (id uuid, tenant_id uuid, user_id uuid, company_guid text, role text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  SELECT t.id, t.tenant_id, t.user_id, t.company_guid, u.role FROM app.api_tokens t JOIN app.users u ON u.id = t.user_id
  WHERE t.token_hash = p_hash AND NOT t.revoked AND t.expires_at > now()
$$;

CREATE OR REPLACE FUNCTION app.wa_user(p_phone text)
RETURNS TABLE (id uuid, tenant_id uuid, name text, role text, linked boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  SELECT u.id, u.tenant_id, u.name, u.role, u.wa_phone = p_phone FROM app.users u
  WHERE u.wa_phone = p_phone OR (u.wa_pending_phone = p_phone AND u.wa_code_expires > now())
  ORDER BY (u.wa_phone = p_phone) DESC LIMIT 1
$$;

-- Atomically claims due schedules (safe with many web replicas): returns tenant + id.
CREATE OR REPLACE FUNCTION app.claim_due_packs()
RETURNS TABLE (id uuid, tenant_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  UPDATE app.pack_schedules s SET last_run_at = now()
  WHERE s.id IN (
    SELECT p.id FROM app.pack_schedules p
    WHERE (p.frequency = 'monthly' AND extract(day FROM now() AT TIME ZONE 'Asia/Kolkata') >= p.day
             AND (p.last_run_at IS NULL OR date_trunc('month', p.last_run_at AT TIME ZONE 'Asia/Kolkata') < date_trunc('month', now() AT TIME ZONE 'Asia/Kolkata')))
       OR (p.frequency = 'weekly' AND extract(isodow FROM now() AT TIME ZONE 'Asia/Kolkata') >= p.day
             AND (p.last_run_at IS NULL OR date_trunc('week', p.last_run_at AT TIME ZONE 'Asia/Kolkata') < date_trunc('week', now() AT TIME ZONE 'Asia/Kolkata')))
    FOR UPDATE SKIP LOCKED LIMIT 20)
  RETURNING s.id, s.tenant_id
$$;

REVOKE ALL ON FUNCTION app.share_link(uuid), app.api_token(text), app.wa_user(text), app.claim_due_packs() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.share_link(uuid), app.api_token(text), app.wa_user(text), app.claim_due_packs() TO web_app;
GRANT SELECT, INSERT, UPDATE ON app.quotes TO web_app;
GRANT SELECT, INSERT ON app.share_links TO web_app;
GRANT UPDATE (revoked, views) ON app.share_links TO web_app;
GRANT SELECT, INSERT, DELETE ON app.pack_schedules TO web_app;
GRANT SELECT, INSERT ON app.pack_files TO web_app;
GRANT SELECT, INSERT ON app.api_tokens TO web_app;
GRANT UPDATE (last_used_at, revoked) ON app.api_tokens TO web_app;
GRANT SELECT, INSERT ON app.wa_seen TO web_app;
GRANT SELECT (totp_enabled, wa_phone, wa_pending_phone, wa_code_expires) ON app.users TO web_app;
GRANT SELECT (totp_secret_enc, totp_last_step, wa_code_hash) ON app.users TO web_app;
GRANT UPDATE (totp_secret_enc, totp_enabled, totp_last_step, wa_phone, wa_pending_phone, wa_code_hash, wa_code_expires) ON app.users TO web_app;

RESET ROLE;

-- ===================== Organisation memory (v0.4) =====================
-- Permission model: every document carries the access list of its source
-- system as principals ('user:<email>', 'group:<id>', 'tenant:*'). A fact is
-- visible to a user only if at least one supporting document is. Checked in SQL
-- at query time, on top of tenant RLS.
SET ROLE agentlayer_owner;

CREATE TABLE IF NOT EXISTS app.mem_connections (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  kind         text NOT NULL CHECK (kind IN ('slack','gmail','gdrive','hubspot','jira','files')),
  name         text NOT NULL,
  base_url     text,                       -- override for self-hosted tools and tests
  secret_enc   text,                       -- AES-GCM encrypted token(s); never returned to clients
  status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active','error','paused')),
  last_error   text,
  cursor       jsonb NOT NULL DEFAULT '{}',
  last_sync_at timestamptz,
  created_by   uuid REFERENCES app.users(id),
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.mem_groups (       -- source groups (channels, shared drives, projects) and their members
  tenant_id uuid NOT NULL REFERENCES app.tenants(id),
  id        text NOT NULL,                  -- e.g. 'slack:C123'
  name      text NOT NULL,
  members   text[] NOT NULL DEFAULT '{}',   -- lower-case emails
  PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS app.mem_docs (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id     uuid NOT NULL REFERENCES app.tenants(id),
  connection_id uuid REFERENCES app.mem_connections(id) ON DELETE CASCADE,
  source        text NOT NULL,              -- slack | gmail | gdrive | hubspot | jira | files | meeting
  external_id   text NOT NULL,
  kind          text NOT NULL,              -- message | email | document | deal | ticket | meeting | file
  title         text NOT NULL DEFAULT '',
  url           text,
  author        text,
  body          text NOT NULL DEFAULT '',
  acl           text[] NOT NULL,            -- principals allowed to see it
  occurred_at   timestamptz NOT NULL,
  content_hash  text NOT NULL,
  extracted_at  timestamptz,                -- facts derived (null = pending)
  deleted_at    timestamptz,
  tsv           tsvector GENERATED ALWAYS AS (to_tsvector('simple', coalesce(title,'') || ' ' || coalesce(body,''))) STORED,
  UNIQUE (tenant_id, source, external_id)
);
CREATE INDEX IF NOT EXISTS mem_docs_tsv ON app.mem_docs USING gin (tsv);
CREATE INDEX IF NOT EXISTS mem_docs_acl ON app.mem_docs USING gin (acl);
CREATE INDEX IF NOT EXISTS mem_docs_pending ON app.mem_docs (tenant_id) WHERE extracted_at IS NULL AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS app.mem_entities (
  id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES app.tenants(id),
  type      text NOT NULL CHECK (type IN ('person','account','project','deal','ticket','topic')),
  name      text NOT NULL,
  keys      text[] NOT NULL DEFAULT '{}',   -- emails, domains, GSTINs, issue keys, CRM ids (lower-case)
  attrs     jsonb NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, type, name)
);
CREATE INDEX IF NOT EXISTS mem_entities_keys ON app.mem_entities USING gin (keys);
CREATE INDEX IF NOT EXISTS mem_entities_name ON app.mem_entities (tenant_id, lower(name));

-- Bi-temporal facts: valid_from/valid_to = when it was true in the world;
-- recorded_at = when we learned it. A newer value of a single-valued
-- predicate closes the older one (superseded_by), never deletes it.
CREATE TABLE IF NOT EXISTS app.mem_facts (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id     uuid NOT NULL REFERENCES app.tenants(id),
  subject_id    uuid NOT NULL REFERENCES app.mem_entities(id) ON DELETE CASCADE,
  predicate     text NOT NULL,
  object_text   text NOT NULL,
  object_id     uuid REFERENCES app.mem_entities(id) ON DELETE SET NULL,
  statement     text NOT NULL,
  valid_from    timestamptz NOT NULL,
  valid_to      timestamptz,
  recorded_at   timestamptz NOT NULL DEFAULT now(),
  source_doc_ids uuid[] NOT NULL,
  method        text NOT NULL CHECK (method IN ('structured','ai')),
  superseded_by uuid
);
CREATE INDEX IF NOT EXISTS mem_facts_subject ON app.mem_facts (tenant_id, subject_id, predicate) WHERE valid_to IS NULL;
CREATE INDEX IF NOT EXISTS mem_facts_docs ON app.mem_facts USING gin (source_doc_ids);

CREATE TABLE IF NOT EXISTS app.mem_agents (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  name         text NOT NULL,
  instructions text NOT NULL CHECK (length(instructions) <= 4000),
  trigger      jsonb NOT NULL,              -- {"type":"schedule","weekdays":[1..5],"hour":9} | {"type":"event","source":"hubspot","event":"deal.stage_changed"}
  actions      text[] NOT NULL DEFAULT '{}', -- allowed action kinds, e.g. {'slack.post'}
  auto_approve text[] NOT NULL DEFAULT '{}', -- subset that runs without human approval (low-risk only)
  model        text NOT NULL DEFAULT 'claude-opus-5-5',
  run_as       uuid NOT NULL REFERENCES app.users(id), -- agents see only what this user can see
  enabled      boolean NOT NULL DEFAULT true,
  last_run_at  timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.mem_agent_runs (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id  uuid NOT NULL REFERENCES app.tenants(id),
  agent_id   uuid NOT NULL REFERENCES app.mem_agents(id) ON DELETE CASCADE,
  reason     text NOT NULL,
  status     text NOT NULL,
  output     text,
  cost_usd   numeric(12,6) NOT NULL DEFAULT 0,
  started_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz
);

CREATE TABLE IF NOT EXISTS app.mem_actions (    -- outbound writes proposed by agents/meetings
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid NOT NULL REFERENCES app.tenants(id),
  run_id      uuid REFERENCES app.mem_agent_runs(id) ON DELETE SET NULL,
  kind        text NOT NULL CHECK (kind IN ('slack.post','jira.create','hubspot.update_deal','email.draft')),
  summary     text NOT NULL,
  payload     jsonb NOT NULL,
  status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','done','failed')),
  decided_by  uuid REFERENCES app.users(id),
  decided_at  timestamptz,
  result      text,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS app.mem_events (     -- change events that can trigger agents
  id         bigserial,
  tenant_id  uuid NOT NULL,
  source     text NOT NULL,
  event      text NOT NULL,
  detail     jsonb NOT NULL DEFAULT '{}',
  at         timestamptz NOT NULL DEFAULT now(),
  handled    boolean NOT NULL DEFAULT false,
  PRIMARY KEY (tenant_id, id)
);

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['mem_connections','mem_groups','mem_docs','mem_entities','mem_facts','mem_agents','mem_agent_runs','mem_actions','mem_events'] LOOP
    EXECUTE format('ALTER TABLE app.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE app.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON app.%I', t);
    EXECUTE format($p$CREATE POLICY tenant_isolation ON app.%I
      USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
      WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)$p$, t);
  END LOOP;
  FOREACH t IN ARRAY ARRAY['mem_connections','mem_agents','mem_events'] LOOP  -- background workers list work across tenants
    EXECUTE format('DROP POLICY IF EXISTS owner_lookup ON app.%I', t);
    EXECUTE format('CREATE POLICY owner_lookup ON app.%I FOR SELECT TO agentlayer_owner USING (true)', t);
  END LOOP;
END $$;

-- Background work discovery (tenant ids only; the work itself runs tenant-scoped).
CREATE OR REPLACE FUNCTION app.mem_work_tenants()
RETURNS TABLE (tenant_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  SELECT DISTINCT tenant_id FROM app.mem_connections WHERE status = 'active'
  UNION SELECT DISTINCT tenant_id FROM app.mem_agents WHERE enabled
$$;
REVOKE ALL ON FUNCTION app.mem_work_tenants() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.mem_work_tenants() TO web_app;

GRANT SELECT, INSERT, UPDATE, DELETE ON app.mem_connections, app.mem_groups, app.mem_docs, app.mem_entities, app.mem_facts,
  app.mem_agents, app.mem_agent_runs, app.mem_actions, app.mem_events TO web_app;
GRANT USAGE ON SEQUENCE app.mem_events_id_seq TO web_app;

RESET ROLE;

-- ===================== WhatsApp: full app in chat (v0.5) =====================
-- Objects created by earlier runs of this section (before it switched roles)
-- are handed to the owner role, so definer functions never run as a superuser.
ALTER TABLE IF EXISTS app.wa_pending OWNER TO agentlayer_owner;
ALTER TABLE IF EXISTS app.approver_devices OWNER TO agentlayer_owner;
DO $$ BEGIN
  IF to_regprocedure('app.claim_draft_events()') IS NOT NULL THEN
    ALTER FUNCTION app.claim_draft_events() OWNER TO agentlayer_owner;
  END IF;
END $$;
SET ROLE agentlayer_owner;
-- Per-user chat preferences.
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS wa_company text;
ALTER TABLE app.users ADD COLUMN IF NOT EXISTS wa_lang text;
DO $$ BEGIN
  ALTER TABLE app.users ADD CONSTRAINT users_wa_lang_chk CHECK (wa_lang IS NULL OR wa_lang IN ('en','hi','ta'));
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
GRANT SELECT (wa_company, wa_lang) ON app.users TO web_app;
GRANT UPDATE (wa_company, wa_lang) ON app.users TO web_app;

-- Single-use, short-lived pending chat actions (a draft awaiting "Submit", a
-- bank statement awaiting a bank choice, a quotation awaiting "Create").
-- Button ids carry only the row id; the row must belong to the tapping user.
CREATE TABLE IF NOT EXISTS app.wa_pending (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid NOT NULL REFERENCES app.tenants(id),
  user_id     uuid NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
  kind        text NOT NULL CHECK (kind IN ('draft','bankrec','quote')),
  payload     jsonb NOT NULL CHECK (octet_length(payload::text) <= 2000000),
  created_at  timestamptz NOT NULL DEFAULT now(),
  expires_at  timestamptz NOT NULL DEFAULT now() + interval '30 minutes'
);
CREATE INDEX IF NOT EXISTS wa_pending_user ON app.wa_pending (user_id, created_at DESC);
ALTER TABLE app.wa_pending ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.wa_pending FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON app.wa_pending;
CREATE POLICY tenant_isolation ON app.wa_pending
  USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
GRANT SELECT, INSERT, DELETE ON app.wa_pending TO web_app;

-- Draft status changes announced on WhatsApp (pending -> owners; posted,
-- failed, rejected -> the person who drafted it). Existing drafts are marked
-- as already announced so a deploy never floods old notifications.
ALTER TABLE app.drafts ADD COLUMN IF NOT EXISTS notified_status text;
DROP POLICY IF EXISTS owner_events_select ON app.drafts;
CREATE POLICY owner_events_select ON app.drafts FOR SELECT TO agentlayer_owner USING (true);
DROP POLICY IF EXISTS owner_events_update ON app.drafts;
CREATE POLICY owner_events_update ON app.drafts FOR UPDATE TO agentlayer_owner USING (true) WITH CHECK (true);
UPDATE app.drafts SET notified_status = status WHERE notified_status IS NULL AND created_at < now() - interval '1 hour';

-- Atomically claims unannounced draft events (safe with many web replicas).
CREATE OR REPLACE FUNCTION app.claim_draft_events()
RETURNS TABLE (tenant_id uuid, draft_id uuid, status text)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  UPDATE app.drafts d SET notified_status = d.status
  WHERE d.id IN (
    SELECT x.id FROM app.drafts x
    WHERE x.notified_status IS DISTINCT FROM x.status AND x.status IN ('pending','posted','failed','rejected')
      AND x.created_at > now() - interval '7 days'
    ORDER BY x.created_at FOR UPDATE SKIP LOCKED LIMIT 50)
  RETURNING d.tenant_id, d.id, d.status
$$;
REVOKE ALL ON FUNCTION app.claim_draft_events() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.claim_draft_events() TO web_app;

-- ===================== Approval devices (v0.6) =====================
-- Each owner may approve from several devices. The primary key is the one
-- pinned on the Tally PC; any other device needs an endorsement signed by a
-- pinned key of the same owner (checked again on the Tally PC), so the cloud
-- can carry trust but never create it. Revoking only ever removes trust.
CREATE TABLE IF NOT EXISTS app.approver_devices (
  key_id          text PRIMARY KEY,
  tenant_id       uuid NOT NULL REFERENCES app.tenants(id),
  user_id         uuid NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
  spki            text NOT NULL,
  label           text NOT NULL DEFAULT '' CHECK (length(label) <= 60),
  is_primary      boolean NOT NULL DEFAULT false,
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','active','revoked')),
  endorser_key_id text,
  endorsement     text,          -- JSON payload signed by the endorser
  endorsement_sig text,
  pending_payload text,          -- endorsement bytes awaiting a signature
  created_at      timestamptz NOT NULL DEFAULT now(),
  activated_at    timestamptz,
  revoked_at      timestamptz
);
CREATE INDEX IF NOT EXISTS approver_devices_user ON app.approver_devices (user_id, status);
ALTER TABLE app.approver_devices ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.approver_devices FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON app.approver_devices;
CREATE POLICY tenant_isolation ON app.approver_devices
  USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
GRANT SELECT, INSERT ON app.approver_devices TO web_app;
GRANT UPDATE (status, endorser_key_id, endorsement, endorsement_sig, pending_payload, activated_at, revoked_at, label) ON app.approver_devices TO web_app;

DROP POLICY IF EXISTS owner_guard_select ON app.approver_devices;
CREATE POLICY owner_guard_select ON app.approver_devices FOR SELECT TO agentlayer_owner USING (true); -- read by the draft_guard trigger
DROP POLICY IF EXISTS owner_migrate ON app.approver_devices;
CREATE POLICY owner_migrate ON app.approver_devices FOR INSERT TO agentlayer_owner WITH CHECK (true); -- one-time copy below
-- Existing single keys become each owner's primary (pinned) device.
INSERT INTO app.approver_devices (key_id, tenant_id, user_id, spki, label, is_primary, status, activated_at)
SELECT u.approver_key_id, u.tenant_id, u.id, u.approver_spki, 'First device', true, 'active', now()
FROM app.users u WHERE u.approver_key_id IS NOT NULL
ON CONFLICT (key_id) DO NOTHING;
RESET ROLE;

-- ===================== Alerts / watches (v0.7) =====================
-- "Remind me when I receive payment from X", "alert me if stock of Y drops
-- below 50". Read-only checks on synced data; no approval needed.
ALTER TABLE IF EXISTS app.watches OWNER TO agentlayer_owner;
ALTER TABLE IF EXISTS app.watch_runs OWNER TO agentlayer_owner;
ALTER TABLE IF EXISTS app.notifications OWNER TO agentlayer_owner;
SET ROLE agentlayer_owner;
CREATE TABLE IF NOT EXISTS app.watches (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id     uuid NOT NULL REFERENCES app.tenants(id),
  company_guid  text NOT NULL,
  user_id       uuid NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
  kind          text NOT NULL CHECK (kind IN ('payment_received','stock_below','overdue_above','balance_below','bill_due_in')),
  params        jsonb NOT NULL CHECK (octet_length(params::text) <= 2000),
  repeat        text NOT NULL DEFAULT 'once' CHECK (repeat IN ('once','rearm')),
  armed         boolean NOT NULL DEFAULT true,
  active        boolean NOT NULL DEFAULT true,
  lang          text NOT NULL DEFAULT 'ta' CHECK (lang IN ('en','hi','ta')),
  fired_count   integer NOT NULL DEFAULT 0,
  last_fired_at timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS watches_company_active ON app.watches (tenant_id, company_guid) WHERE active;
CREATE INDEX IF NOT EXISTS watches_user ON app.watches (user_id, created_at DESC);

-- Which sync each company's watches were last checked against (one checker wins per sync).
CREATE TABLE IF NOT EXISTS app.watch_runs (
  tenant_id       uuid NOT NULL,
  company_guid    text NOT NULL,
  checked_sync_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, company_guid)
);

-- In-app notifications (alerts that fired), alongside WhatsApp.
CREATE TABLE IF NOT EXISTS app.notifications (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id    uuid NOT NULL REFERENCES app.tenants(id),
  user_id      uuid NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
  company_guid text NOT NULL,
  watch_id     uuid REFERENCES app.watches(id) ON DELETE SET NULL,
  body         text NOT NULL CHECK (length(body) <= 2000),
  created_at   timestamptz NOT NULL DEFAULT now(),
  read_at      timestamptz
);
CREATE INDEX IF NOT EXISTS notifications_user_unread ON app.notifications (user_id, created_at DESC) WHERE read_at IS NULL;

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['watches','watch_runs','notifications'] LOOP
    EXECUTE format('ALTER TABLE app.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE app.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON app.%I', t);
    EXECUTE format($p$CREATE POLICY tenant_isolation ON app.%I
      USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
      WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)$p$, t);
  END LOOP;
END $$;
-- The cross-tenant claim below runs as the owner.
DROP POLICY IF EXISTS owner_claim ON app.watch_runs;
CREATE POLICY owner_claim ON app.watch_runs FOR ALL TO agentlayer_owner USING (true) WITH CHECK (true);
DROP POLICY IF EXISTS owner_claim_select ON app.watches;
CREATE POLICY owner_claim_select ON app.watches FOR SELECT TO agentlayer_owner USING (true);
DROP POLICY IF EXISTS owner_claim_select ON app.companies;
CREATE POLICY owner_claim_select ON app.companies FOR SELECT TO agentlayer_owner USING (true);

-- Returns companies with active watches whose data changed since their last
-- check, marking them checked. Safe with many web replicas: each sync is
-- claimed by exactly one of them.
CREATE OR REPLACE FUNCTION app.claim_watch_checks()
RETURNS TABLE (tenant_id uuid, company_guid text)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  INSERT INTO app.watch_runs AS w (tenant_id, company_guid, checked_sync_at)
  SELECT c.tenant_id, c.guid, c.last_sync_at FROM app.companies c
  WHERE EXISTS (SELECT 1 FROM app.watches x WHERE x.tenant_id = c.tenant_id AND x.company_guid = c.guid AND x.active)
  ON CONFLICT ON CONSTRAINT watch_runs_pkey DO UPDATE SET checked_sync_at = EXCLUDED.checked_sync_at
    WHERE w.checked_sync_at IS DISTINCT FROM EXCLUDED.checked_sync_at
  RETURNING w.tenant_id, w.company_guid
$$;
REVOKE ALL ON FUNCTION app.claim_watch_checks() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.claim_watch_checks() TO web_app;

GRANT SELECT, INSERT ON app.watches TO web_app;
GRANT UPDATE (armed, active, fired_count, last_fired_at) ON app.watches TO web_app;
GRANT SELECT, INSERT, DELETE ON app.watch_runs TO web_app;
GRANT SELECT, INSERT ON app.notifications TO web_app;
GRANT UPDATE (read_at) ON app.notifications TO web_app;

-- WhatsApp: an alert waiting for "Create alert".
ALTER TABLE app.wa_pending DROP CONSTRAINT IF EXISTS wa_pending_kind_check;
ALTER TABLE app.wa_pending ADD CONSTRAINT wa_pending_kind_check CHECK (kind IN ('draft','bankrec','quote','watch'));
RESET ROLE;

-- ===================== Push notifications (v0.8) =====================
-- Web Push subscriptions: one row per browser/phone that allowed notifications.
-- The endpoint is a capability URL known only to that browser; payloads are
-- encrypted to the browser's key (RFC 8291), so the push service can't read them.
SET ROLE agentlayer_owner;
CREATE TABLE IF NOT EXISTS app.push_subs (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid NOT NULL REFERENCES app.tenants(id),
  user_id     uuid NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
  endpoint    text NOT NULL UNIQUE CHECK (length(endpoint) <= 1000),
  p256dh      text NOT NULL CHECK (length(p256dh) <= 200),
  auth        text NOT NULL CHECK (length(auth) <= 100),
  lang        text NOT NULL DEFAULT 'ta' CHECK (lang IN ('en','hi','ta')),
  label       text NOT NULL DEFAULT '' CHECK (length(label) <= 60),
  created_at  timestamptz NOT NULL DEFAULT now(),
  last_ok_at  timestamptz
);
CREATE INDEX IF NOT EXISTS push_subs_user ON app.push_subs (user_id);
ALTER TABLE app.push_subs ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.push_subs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON app.push_subs;
CREATE POLICY tenant_isolation ON app.push_subs
  USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
DROP POLICY IF EXISTS owner_release ON app.push_subs;
CREATE POLICY owner_release ON app.push_subs FOR ALL TO agentlayer_owner USING (true) WITH CHECK (true);
GRANT SELECT, INSERT, DELETE ON app.push_subs TO web_app;
GRANT UPDATE (user_id, p256dh, auth, lang, label, last_ok_at) ON app.push_subs TO web_app;

-- A browser that signs in to another account (possibly another tenant) takes
-- its endpoint with it: the old registration is dropped wherever it is, so one
-- browser never receives two accounts' notifications. Only the browser itself
-- knows its endpoint, so this can't be used against anyone else.
CREATE OR REPLACE FUNCTION app.push_release(p_endpoint text)
RETURNS void LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = app, pg_temp AS $$
  DELETE FROM app.push_subs WHERE endpoint = p_endpoint
$$;
REVOKE ALL ON FUNCTION app.push_release(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.push_release(text) TO web_app;

-- Notifications now also cover entry updates (awaiting approval, posted, ...)
-- and carry the screen to open.
ALTER TABLE app.notifications ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'alert';
ALTER TABLE app.notifications ADD COLUMN IF NOT EXISTS url text;
DO $$ BEGIN
  ALTER TABLE app.notifications ADD CONSTRAINT notifications_kind_chk CHECK (kind IN ('alert','entry','test'));
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN
  ALTER TABLE app.notifications ADD CONSTRAINT notifications_url_chk CHECK (url IS NULL OR url ~ '^/#/[a-z]{1,20}$');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
CREATE INDEX IF NOT EXISTS notifications_user_recent ON app.notifications (user_id, created_at DESC);
RESET ROLE;

-- Malayalam and Arabic (Dec 2026): widen every language check to the five supported languages.
SET ROLE agentlayer_owner;
ALTER TABLE app.pack_schedules DROP CONSTRAINT IF EXISTS pack_schedules_lang_check;
ALTER TABLE app.pack_schedules ADD CONSTRAINT pack_schedules_lang_check CHECK (lang IN ('en','hi','ta','ml','ar'));
ALTER TABLE app.users DROP CONSTRAINT IF EXISTS users_wa_lang_chk;
ALTER TABLE app.users ADD CONSTRAINT users_wa_lang_chk CHECK (wa_lang IS NULL OR wa_lang IN ('en','hi','ta','ml','ar'));
ALTER TABLE app.watches DROP CONSTRAINT IF EXISTS watches_lang_check;
ALTER TABLE app.watches ADD CONSTRAINT watches_lang_check CHECK (lang IN ('en','hi','ta','ml','ar'));
ALTER TABLE app.push_subs DROP CONSTRAINT IF EXISTS push_subs_lang_check;
ALTER TABLE app.push_subs ADD CONSTRAINT push_subs_lang_check CHECK (lang IN ('en','hi','ta','ml','ar'));
RESET ROLE;

-- A company's country (from Tally) decides currency and tax: IN = rupees and GST, AE = dirhams and VAT.
SET ROLE agentlayer_owner;
ALTER TABLE app.companies ADD COLUMN IF NOT EXISTS region text NOT NULL DEFAULT 'IN';
ALTER TABLE app.companies DROP CONSTRAINT IF EXISTS companies_region_check;
ALTER TABLE app.companies ADD CONSTRAINT companies_region_check CHECK (region IN ('IN','AE'));
RESET ROLE;
