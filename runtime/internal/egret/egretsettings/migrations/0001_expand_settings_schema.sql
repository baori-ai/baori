-- The customer's Egret settings, version 1 (step 8.3, RB F10, FR-11): an expand file.
--
-- Applied by the runtime console in the customer's Postgres, never by php artisan migrate, in one
-- transaction, as the settings role that owns the schema egret_settings (its own database user, which
-- has no grant on run data). Every row carries the company ULID. Files run in version order; an expand
-- file only adds, so the previous version keeps working; a contract file ships a release after its
-- expand. The audit chain has the same sequence, previous_hash and hash columns as Egret's
-- audit_events and the same append-only rule.

create table egret_settings.schema_versions (
    version integer primary key,
    name varchar(128) not null,
    applied_at timestamp(6) with time zone not null default now()
);

create table egret_settings.environments (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    name varchar(64) not null,
    kind varchar(16) not null check (kind in ('development', 'staging', 'production', 'custom')),
    created_at timestamp(6) with time zone not null default now(),
    updated_at timestamp(6) with time zone not null default now()
);
create index environments_company on egret_settings.environments (company_ulid);

create table egret_settings.environment_locations (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    environment_id bigint not null references egret_settings.environments (id) on delete cascade,
    cloud_account_ref varchar(64) not null,
    region varchar(32) not null,
    is_home boolean not null default false,
    created_at timestamp(6) with time zone not null default now()
);
create index environment_locations_company on egret_settings.environment_locations (company_ulid);

create table egret_settings.placements (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    environment_id bigint not null references egret_settings.environments (id) on delete cascade,
    location_id bigint not null references egret_settings.environment_locations (id) on delete restrict,
    agent_ulid char(26) not null,
    created_at timestamp(6) with time zone not null default now(),
    updated_at timestamp(6) with time zone not null default now()
);
create index placements_company on egret_settings.placements (company_ulid);

create table egret_settings.connection_mappings (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    environment_id bigint not null references egret_settings.environments (id) on delete cascade,
    connection_name varchar(64) not null,
    target_ref varchar(255) not null,
    created_at timestamp(6) with time zone not null default now(),
    updated_at timestamp(6) with time zone not null default now()
);
create index connection_mappings_company on egret_settings.connection_mappings (company_ulid);

create table egret_settings.data_rules (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    environment_id bigint null references egret_settings.environments (id) on delete cascade,
    rule_code varchar(64) not null,
    value_code varchar(64) not null,
    created_at timestamp(6) with time zone not null default now(),
    updated_at timestamp(6) with time zone not null default now()
);
create index data_rules_company on egret_settings.data_rules (company_ulid);

create table egret_settings.cloud_resources (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    location_id bigint not null references egret_settings.environment_locations (id) on delete restrict,
    resource_type varchar(64) not null,
    resource_ref varchar(512) not null,
    tags jsonb not null default '{}'::jsonb,
    status varchar(32) not null,
    estimated_cost_minor bigint null,
    currency char(3) null,
    estimated_at timestamp(6) with time zone null,
    created_at timestamp(6) with time zone not null default now(),
    updated_at timestamp(6) with time zone not null default now()
);
create index cloud_resources_company on egret_settings.cloud_resources (company_ulid);

create table egret_settings.releases (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    environment_id bigint not null references egret_settings.environments (id) on delete cascade,
    version varchar(64) not null,
    state varchar(16) not null,
    created_at timestamp(6) with time zone not null default now()
);
create index releases_company on egret_settings.releases (company_ulid);

create table egret_settings.release_history (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    release_id bigint not null references egret_settings.releases (id) on delete cascade,
    state varchar(16) not null,
    recorded_at timestamp(6) with time zone not null default now()
);
create index release_history_company on egret_settings.release_history (company_ulid);

create table egret_settings.settings_history (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    table_name varchar(64) not null,
    row_ulid char(26) not null,
    change varchar(16) not null check (change in ('created', 'changed', 'removed')),
    changed_by char(26) null,
    changed_at timestamp(6) with time zone not null default now()
);
create index settings_history_company on egret_settings.settings_history (company_ulid, changed_at);

-- The delivered audit chain, stored once per event ULID: a repeated delivery is confirmed once and never
-- stored twice (FR-6). Each company's chain is verifiable alone from its genesis.
create table egret_settings.audit_chain (
    id bigserial primary key,
    ulid char(26) not null unique,
    company_ulid char(26) not null,
    sequence bigint not null,
    recorded_at timestamp(6) with time zone not null,
    code varchar(64) not null,
    actor_kind varchar(32) not null,
    actor_id char(26) null,
    subject_kind varchar(32) not null,
    subject_id char(26) not null,
    object_kind varchar(32) null,
    object_id char(26) null,
    reason varchar(64) null,
    codes jsonb null,
    previous_hash char(64) not null,
    hash char(64) not null,
    stored_at timestamp(6) with time zone not null default now(),
    unique (company_ulid, sequence)
);

create function egret_settings.audit_chain_guard() returns trigger language plpgsql as $guard$
begin
    raise exception 'egret_settings.audit_chain is append-only: % is refused', tg_op using errcode = 'P0001';
end;
$guard$;

create trigger audit_chain_append_only before update or delete on egret_settings.audit_chain
    for each row execute function egret_settings.audit_chain_guard();
create trigger audit_chain_no_truncate before truncate on egret_settings.audit_chain
    for each statement execute function egret_settings.audit_chain_guard();

insert into egret_settings.schema_versions (version, name) values (1, '0001_expand_settings_schema');
