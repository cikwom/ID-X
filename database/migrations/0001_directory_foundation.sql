-- ID-X directory foundation
-- PostgreSQL 15+
-- This migration creates the directory data model only. It does not seed officer
-- records, activate agency destinations, or enable public complaint submissions.

BEGIN;

CREATE TABLE directory_sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_type TEXT NOT NULL CHECK (source_type IN (
        'official_website', 'official_publication', 'official_response',
        'legislation', 'other'
    )),
    title TEXT NOT NULL,
    source_url TEXT,
    issuing_body TEXT,
    publication_date DATE,
    checked_at TIMESTAMPTZ,
    checked_by UUID,
    review_status TEXT NOT NULL DEFAULT 'pending'
        CHECK (review_status IN ('pending', 'approved', 'rejected', 'expired')),
    internal_review_note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (source_url IS NULL OR source_url ~ '^https?://')
);

CREATE TABLE jurisdictions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id UUID REFERENCES jurisdictions(id) ON DELETE RESTRICT,
    jurisdiction_type TEXT NOT NULL
        CHECK (jurisdiction_type IN ('country', 'state', 'lga')),
    country_code CHAR(2) NOT NULL DEFAULT 'NG',
    code TEXT,
    name TEXT NOT NULL,
    source_id UUID REFERENCES directory_sources(id) ON DELETE RESTRICT,
    verification_status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (verification_status IN ('unverified', 'pending', 'verified', 'disputed')),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (parent_id, name),
    CHECK (verification_status <> 'verified' OR (source_id IS NOT NULL AND verified_at IS NOT NULL)),
    CHECK (
        (jurisdiction_type = 'country' AND parent_id IS NULL) OR
        (jurisdiction_type IN ('state', 'lga') AND parent_id IS NOT NULL)
    )
);

CREATE TABLE agencies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL UNIQUE,
    acronym TEXT,
    description TEXT,
    verification_status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (verification_status IN ('unverified', 'pending', 'verified', 'disputed')),
    source_id UUID REFERENCES directory_sources(id) ON DELETE RESTRICT,
    verified_at TIMESTAMPTZ,
    is_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (is_enabled = FALSE OR verification_status = 'verified'),
    CHECK (verification_status <> 'verified' OR (source_id IS NOT NULL AND verified_at IS NOT NULL))
);

CREATE TABLE agency_commands (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agency_id UUID NOT NULL REFERENCES agencies(id) ON DELETE RESTRICT,
    parent_command_id UUID REFERENCES agency_commands(id) ON DELETE RESTRICT,
    jurisdiction_id UUID REFERENCES jurisdictions(id) ON DELETE RESTRICT,
    command_type TEXT NOT NULL
        CHECK (command_type IN ('headquarters', 'state', 'area', 'sector', 'unit', 'other')),
    name TEXT NOT NULL,
    public_contact_url TEXT,
    public_phone TEXT,
    verification_status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (verification_status IN ('unverified', 'pending', 'verified', 'disputed')),
    source_id UUID REFERENCES directory_sources(id) ON DELETE RESTRICT,
    verified_at TIMESTAMPTZ,
    is_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (is_enabled = FALSE OR verification_status = 'verified'),
    CHECK (verification_status <> 'verified' OR (source_id IS NOT NULL AND verified_at IS NOT NULL)),
    UNIQUE (id, agency_id),
    CHECK (public_contact_url IS NULL OR public_contact_url ~ '^https?://')
);

CREATE TABLE officers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agency_id UUID NOT NULL REFERENCES agencies(id) ON DELETE RESTRICT,
    command_id UUID,
    jurisdiction_id UUID REFERENCES jurisdictions(id) ON DELETE RESTRICT,
    full_name TEXT NOT NULL,
    official_rank_or_title TEXT,
    public_role_description TEXT,
    verification_status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (verification_status IN ('unverified', 'pending', 'verified', 'disputed', 'removed')),
    source_id UUID REFERENCES directory_sources(id) ON DELETE RESTRICT,
    verified_at TIMESTAMPTZ,
    public_listing_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (command_id, agency_id) REFERENCES agency_commands(id, agency_id) ON DELETE RESTRICT,
    CHECK (
        public_listing_enabled = FALSE OR
        (verification_status = 'verified' AND source_id IS NOT NULL AND verified_at IS NOT NULL)
    )
);

-- Official identifiers are encrypted by the application before storage.
-- lookup_hash is a keyed HMAC for exact matching; never use an ordinary hash.
-- Encryption/HMAC keys must live outside the database and must not be logged.
CREATE TABLE officer_identifiers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    officer_id UUID NOT NULL REFERENCES officers(id) ON DELETE CASCADE,
    identifier_type TEXT NOT NULL
        CHECK (identifier_type IN ('service_number', 'official_id')),
    encrypted_value TEXT NOT NULL,
    lookup_hash BYTEA NOT NULL,
    visibility TEXT NOT NULL DEFAULT 'restricted'
        CHECK (visibility IN ('restricted', 'public')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (officer_id, identifier_type),
    UNIQUE (officer_id, identifier_type)
);

CREATE TABLE officer_verification_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    officer_id UUID NOT NULL REFERENCES officers(id) ON DELETE RESTRICT,
    source_id UUID NOT NULL REFERENCES directory_sources(id) ON DELETE RESTRICT,
    decision TEXT NOT NULL
        CHECK (decision IN ('verified', 'not_verified', 'disputed', 'revoked')),
    reviewer_reference UUID NOT NULL,
    reviewed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    internal_note TEXT
);

CREATE TABLE officer_source_links (
    officer_id UUID NOT NULL REFERENCES officers(id) ON DELETE CASCADE,
    source_id UUID NOT NULL REFERENCES directory_sources(id) ON DELETE RESTRICT,
    relationship TEXT NOT NULL DEFAULT 'supports_record',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (officer_id, source_id)
);

CREATE INDEX idx_jurisdictions_parent ON jurisdictions(parent_id);
CREATE UNIQUE INDEX idx_jurisdictions_root_name ON jurisdictions(name) WHERE parent_id IS NULL;
CREATE INDEX idx_commands_agency_jurisdiction ON agency_commands(agency_id, jurisdiction_id);
CREATE INDEX idx_officers_directory_search ON officers(agency_id, jurisdiction_id, verification_status);
CREATE INDEX idx_officers_command ON officers(command_id);
CREATE INDEX idx_officer_identifiers_lookup ON officer_identifiers(identifier_type, lookup_hash);
CREATE INDEX idx_verification_reviews_officer_date
    ON officer_verification_reviews(officer_id, reviewed_at DESC);

-- Deliberately seed agency categories as unverified and disabled. An administrator
-- must attach and review authoritative sources before enabling any agency or route.
INSERT INTO agencies (code, name, acronym) VALUES
    ('NPF', 'Nigeria Police Force', 'NPF'),
    ('FRSC', 'Federal Road Safety Corps', 'FRSC'),
    ('STATE_VIO', 'State Vehicle Inspection Authority', 'VIO'),
    ('NSCDC', 'Nigeria Security and Civil Defence Corps', 'NSCDC'),
    ('NCS', 'Nigeria Customs Service', 'NCS'),
    ('NIS', 'Nigeria Immigration Service', 'NIS');

INSERT INTO jurisdictions (jurisdiction_type, country_code, code, name)
VALUES ('country', 'NG', 'NG', 'Nigeria');

COMMIT;
