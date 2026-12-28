-- LandedTT import compliance reference data.
--
-- Adds the sample Trinidad and Tobago import compliance ruleset used by the
-- Go import-compliance service (services/import-compliance): rulesets, rules
-- with their HS prefixes, keywords, agencies, permits and checklist steps, and
-- tables for recorded cart screenings and their item results, plus the
-- import_compliance_rule_catalog view.
--
-- The seeded rules are a SAMPLE set for screening only. They are not an
-- official list and must be verified against the Trinidad and Tobago Customs
-- and Excise Division and the Ministry of Trade and Industry.
--
-- Apply after the freight quotes schema:
--   psql "$DATABASE_URL" -f db/schema.sql -f db/seed.sql -f db/import_compliance.sql
--
-- Safe to re-run: tables use IF NOT EXISTS and rows are upserted.

BEGIN;

CREATE TABLE IF NOT EXISTS import_compliance_rulesets (
    id                text PRIMARY KEY,
    version           text        NOT NULL,
    status            text        NOT NULL DEFAULT 'sample' CHECK (status = 'sample'),
    disclaimer        text        NOT NULL,
    sources_to_verify text[]      NOT NULL DEFAULT '{}',
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS import_compliance_rules (
    ruleset_id  text    NOT NULL REFERENCES import_compliance_rulesets (id) ON DELETE CASCADE,
    id          text    NOT NULL,
    title       text    NOT NULL,
    outcome     text    NOT NULL CHECK (outcome IN ('review', 'restricted', 'prohibited')),
    hs_prefixes text[]  NOT NULL DEFAULT '{}',
    keywords    text[]  NOT NULL DEFAULT '{}',
    agencies    text[]  NOT NULL DEFAULT '{}',
    permits     text[]  NOT NULL DEFAULT '{}',
    summary     text    NOT NULL DEFAULT '',
    checklist   text[]  NOT NULL DEFAULT '{}',
    sort_order  integer NOT NULL DEFAULT 0,
    PRIMARY KEY (ruleset_id, id),
    CHECK (cardinality(hs_prefixes) > 0 OR cardinality(keywords) > 0)
);

CREATE TABLE IF NOT EXISTS import_compliance_checks (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    reference        text,
    ruleset_id       text        NOT NULL REFERENCES import_compliance_rulesets (id),
    ruleset_version  text        NOT NULL,
    outcome          text        NOT NULL CHECK (outcome IN ('clear', 'review', 'restricted', 'prohibited')),
    item_count       integer     NOT NULL CHECK (item_count > 0),
    prohibited_count integer     NOT NULL DEFAULT 0 CHECK (prohibited_count >= 0),
    restricted_count integer     NOT NULL DEFAULT 0 CHECK (restricted_count >= 0),
    review_count     integer     NOT NULL DEFAULT 0 CHECK (review_count >= 0),
    required_permits text[]      NOT NULL DEFAULT '{}',
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS import_compliance_checks_created_at_idx
    ON import_compliance_checks (created_at DESC);

CREATE TABLE IF NOT EXISTS import_compliance_check_items (
    check_id       bigint  NOT NULL REFERENCES import_compliance_checks (id) ON DELETE CASCADE,
    line_no        integer NOT NULL CHECK (line_no >= 0),
    description    text,
    hs_code        text,
    quantity       numeric(12, 3) CHECK (quantity IS NULL OR quantity > 0),
    origin_country text,
    outcome        text    NOT NULL CHECK (outcome IN ('clear', 'review', 'restricted', 'prohibited')),
    matched_rules  text[]  NOT NULL DEFAULT '{}',
    warnings       text[]  NOT NULL DEFAULT '{}',
    PRIMARY KEY (check_id, line_no),
    CHECK (description IS NOT NULL OR hs_code IS NOT NULL)
);

CREATE OR REPLACE VIEW import_compliance_rule_catalog AS
SELECT r.ruleset_id,
       s.version AS ruleset_version,
       s.status  AS ruleset_status,
       r.id      AS rule_id,
       r.title,
       r.outcome,
       r.hs_prefixes,
       r.keywords,
       r.agencies,
       r.permits
FROM import_compliance_rules r
JOIN import_compliance_rulesets s ON s.id = r.ruleset_id
ORDER BY r.ruleset_id, r.sort_order;

INSERT INTO import_compliance_rulesets (id, version, status, disclaimer, sources_to_verify)
VALUES ('tt-import-sample', '2026.12', 'sample',
        'Sample screening rules for imports into Trinidad and Tobago. This is not an official list, not legal advice, and does not confirm that any item may be imported. Verify every result with the Trinidad and Tobago Customs and Excise Division, the Ministry of Trade and Industry and the licensing agency named for the item before shipping.',
        ARRAY['Trinidad and Tobago Customs and Excise Division: prohibited and restricted imports', 'Ministry of Trade and Industry: import licensing and negative list', 'The licensing agency named on each matched rule']::text[])
ON CONFLICT (id) DO UPDATE SET
    version = EXCLUDED.version,
    status = EXCLUDED.status,
    disclaimer = EXCLUDED.disclaimer,
    sources_to_verify = EXCLUDED.sources_to_verify,
    updated_at = now();

INSERT INTO import_compliance_rules
    (ruleset_id, id, title, outcome, hs_prefixes, keywords, agencies, permits, summary, checklist, sort_order)
VALUES
    ('tt-import-sample', 'narcotics', 'Narcotic drugs and psychotropic substances', 'prohibited',
     ARRAY['1211.30', '1211.40', '2939.11', '2939.19', '2939.41', '2939.42', '2939.43', '2939.44', '2939.45', '2939.49']::text[],
     ARRAY['cocaine', 'heroin', 'cannabis', 'marijuana', 'ganja', 'narcotic', 'narcotics', 'opium', 'methamphetamine', 'ecstasy', 'fentanyl']::text[],
     ARRAY['Customs and Excise Division', 'Ministry of Health (sample reference)']::text[],
     '{}'::text[],
     'Narcotic drugs and psychotropic substances are treated as prohibited unless an authorised body imports them under official control.',
     ARRAY['Do not ship. Confirm the legal position with the Customs and Excise Division before any further step.']::text[], 1),
    ('tt-import-sample', 'counterfeit-currency', 'Counterfeit currency, coins and securities', 'prohibited',
     '{}'::text[],
     ARRAY['counterfeit currency', 'counterfeit money', 'counterfeit notes', 'counterfeit coins', 'fake currency', 'forged banknotes', 'forged currency']::text[],
     ARRAY['Customs and Excise Division', 'Trinidad and Tobago Police Service (sample reference)']::text[],
     '{}'::text[],
     'Counterfeit currency and securities are treated as prohibited.',
     ARRAY['Do not ship. Confirm the legal position with the Customs and Excise Division.']::text[], 2),
    ('tt-import-sample', 'counterfeit-goods', 'Counterfeit or pirated goods', 'prohibited',
     '{}'::text[],
     ARRAY['counterfeit', 'counterfeits', 'replica designer', 'knockoff', 'knock-off', 'pirated', 'fake designer', 'fake branded']::text[],
     ARRAY['Customs and Excise Division', 'Intellectual Property Office (sample reference)']::text[],
     '{}'::text[],
     'Goods that infringe trade marks or copyright are treated as prohibited and may be detained.',
     ARRAY['Do not ship counterfeit or pirated goods.', 'Keep invoices and proof of authenticity for branded goods.']::text[], 3),
    ('tt-import-sample', 'obscene-material', 'Obscene or indecent publications and articles', 'prohibited',
     '{}'::text[],
     ARRAY['obscene', 'obscenity', 'indecent material', 'pornographic', 'pornography']::text[],
     ARRAY['Customs and Excise Division']::text[],
     '{}'::text[],
     'Obscene or indecent publications and articles are treated as prohibited.',
     ARRAY['Do not ship. Confirm the legal position with the Customs and Excise Division.']::text[], 4),
    ('tt-import-sample', 'offensive-weapons', 'Flick knives, switchblades and similar offensive weapons', 'prohibited',
     '{}'::text[],
     ARRAY['flick knife', 'switchblade', 'switch blade', 'gravity knife', 'knuckle duster', 'knuckle dusters', 'brass knuckles', 'stun gun', 'taser']::text[],
     ARRAY['Customs and Excise Division', 'Trinidad and Tobago Police Service (sample reference)']::text[],
     '{}'::text[],
     'Certain offensive weapons are treated as prohibited.',
     ARRAY['Do not ship. Confirm the legal position with the Customs and Excise Division.']::text[], 5),
    ('tt-import-sample', 'firearms', 'Firearms, ammunition and parts', 'restricted',
     ARRAY['9301', '9302', '9303', '9304', '9305', '9306']::text[],
     ARRAY['firearm', 'firearms', 'handgun', 'pistol', 'revolver', 'rifle', 'shotgun', 'ammunition', 'ammo', 'cartridge case', 'gun barrel', 'air rifle', 'air pistol', 'pellet gun']::text[],
     ARRAY['Commissioner of Police, Firearms Permit Section (sample reference)', 'Customs and Excise Division']::text[],
     ARRAY['Firearms import permit or licence issued before shipment (sample reference)']::text[],
     'Firearms, ammunition and their parts are restricted and need prior authorisation.',
     ARRAY['Obtain the firearms import permit before the goods are shipped.', 'Declare the goods to Customs with the permit.']::text[], 6),
    ('tt-import-sample', 'explosives', 'Explosives, fireworks and pyrotechnics', 'restricted',
     ARRAY['3601', '3602', '3603', '3604']::text[],
     ARRAY['explosive', 'explosives', 'firework', 'fireworks', 'firecracker', 'firecrackers', 'detonator', 'detonators', 'gunpowder', 'pyrotechnic', 'pyrotechnics', 'dynamite']::text[],
     ARRAY['Commissioner of Police (sample reference)', 'Customs and Excise Division']::text[],
     ARRAY['Explosives import permit (sample reference)']::text[],
     'Explosives and pyrotechnics are restricted and need prior authorisation.',
     ARRAY['Obtain the explosives permit before shipment.', 'Check carrier rules: most couriers refuse explosives and fireworks.']::text[], 7),
    ('tt-import-sample', 'pharmaceuticals', 'Medicines, pharmaceuticals and supplements', 'restricted',
     ARRAY['3001', '3002', '3003', '3004']::text[],
     ARRAY['medicine', 'medicines', 'medication', 'prescription drug', 'prescription drugs', 'pharmaceutical', 'pharmaceuticals', 'antibiotic', 'antibiotics', 'insulin', 'vaccine', 'vaccines', 'vitamins', 'vitamin', 'supplement', 'supplements', 'dietary supplement']::text[],
     ARRAY['Chemistry, Food and Drugs Division, Ministry of Health (sample reference)']::text[],
     ARRAY['Drug import approval or registration where required (sample reference)']::text[],
     'Medicines and some health products are restricted and may need approval or registration.',
     ARRAY['Check whether the product is registered and whether approval is needed.', 'Keep the prescription and original labelled packaging for personal medication.']::text[], 8),
    ('tt-import-sample', 'plants', 'Plants, seeds, bulbs and plant products', 'restricted',
     ARRAY['06', '07', '08', '10', '12']::text[],
     ARRAY['plant', 'plants', 'seed', 'seeds', 'bulb', 'bulbs', 'seedling', 'seedlings', 'cutting', 'cuttings', 'soil', 'fresh fruit', 'fresh vegetables', 'grain', 'grains']::text[],
     ARRAY['Plant Quarantine Unit, Ministry of Agriculture, Land and Fisheries (sample reference)']::text[],
     ARRAY['Plant import permit (sample reference)', 'Phytosanitary certificate from the exporting country (sample reference)']::text[],
     'Plants, seeds and plant products are restricted to protect against pests and disease.',
     ARRAY['Apply for a plant import permit before shipment.', 'Obtain a phytosanitary certificate from the exporting country.', 'Declare the goods for inspection on arrival.']::text[], 9),
    ('tt-import-sample', 'live-animals', 'Live animals', 'restricted',
     ARRAY['01']::text[],
     ARRAY['live animal', 'live animals', 'puppy', 'puppies', 'kitten', 'kittens', 'live bird', 'live birds', 'live fish', 'reptile', 'reptiles', 'livestock', 'pet bird']::text[],
     ARRAY['Animal Health Division, Ministry of Agriculture, Land and Fisheries (sample reference)']::text[],
     ARRAY['Animal import permit (sample reference)', 'Veterinary health certificate (sample reference)']::text[],
     'Live animals are restricted and need veterinary clearance.',
     ARRAY['Apply for an animal import permit before shipment.', 'Obtain a veterinary health certificate.', 'Check quarantine requirements.']::text[], 10),
    ('tt-import-sample', 'animal-products', 'Meat, dairy and other animal products', 'restricted',
     ARRAY['02', '04', '05', '1601', '1602']::text[],
     ARRAY['meat', 'beef', 'pork', 'poultry', 'chicken', 'sausage', 'sausages', 'cheese', 'milk powder', 'butter', 'eggs', 'honey', 'leather hide', 'animal feed', 'pet food']::text[],
     ARRAY['Animal Health Division, Ministry of Agriculture, Land and Fisheries (sample reference)']::text[],
     ARRAY['Animal product import permit (sample reference)', 'Veterinary certificate from the exporting country (sample reference)']::text[],
     'Meat, dairy and other animal products are restricted for animal health reasons.',
     ARRAY['Apply for an animal product import permit before shipment.', 'Obtain a veterinary certificate from the exporting country.']::text[], 11),
    ('tt-import-sample', 'pesticides', 'Pesticides and toxic chemicals', 'restricted',
     ARRAY['3808']::text[],
     ARRAY['pesticide', 'pesticides', 'insecticide', 'herbicide', 'fungicide', 'rodenticide', 'weed killer', 'weedkiller']::text[],
     ARRAY['Pesticides and Toxic Chemicals Control Board (sample reference)']::text[],
     ARRAY['Pesticide import licence or registration (sample reference)']::text[],
     'Pesticides and toxic chemicals are restricted and may need registration.',
     ARRAY['Check registration and licensing before shipment.', 'Include the safety data sheet.']::text[], 12),
    ('tt-import-sample', 'radio-equipment', 'Radio, wireless and telecommunications equipment', 'restricted',
     ARRAY['8517', '8525.60', '8526']::text[],
     ARRAY['router', 'routers', 'wifi router', 'wi-fi router', 'wireless router', 'walkie talkie', 'walkie-talkie', 'two-way radio', 'radio transmitter', 'transmitter', 'cb radio', 'ham radio', 'satellite phone', 'modem', 'drone', 'drones', 'quadcopter']::text[],
     ARRAY['Telecommunications Authority of Trinidad and Tobago (sample reference)']::text[],
     ARRAY['Equipment approval or import authorisation for radio equipment (sample reference)']::text[],
     'Radio and wireless equipment may need type approval or authorisation before import.',
     ARRAY['Check whether the equipment needs approval or authorisation.', 'Keep the model number and technical specifications.']::text[], 13),
    ('tt-import-sample', 'alcohol', 'Alcoholic beverages', 'restricted',
     ARRAY['2203', '2204', '2205', '2206', '2207', '2208']::text[],
     ARRAY['beer', 'wine', 'rum', 'whisky', 'whiskey', 'vodka', 'gin', 'tequila', 'liqueur', 'brandy', 'spirits', 'alcoholic']::text[],
     ARRAY['Customs and Excise Division', 'Ministry of Trade and Industry (sample reference)']::text[],
     ARRAY['Import licence for alcoholic beverages where required (sample reference)']::text[],
     'Alcoholic beverages are restricted and attract excise duty.',
     ARRAY['Check whether an import licence is required.', 'Budget for customs duty, excise duty and VAT.']::text[], 14),
    ('tt-import-sample', 'tobacco', 'Tobacco and tobacco products', 'restricted',
     ARRAY['24']::text[],
     ARRAY['tobacco', 'cigarette', 'cigarettes', 'cigar', 'cigars', 'rolling tobacco', 'shisha', 'hookah tobacco', 'e-cigarette', 'e-cigarettes', 'vape', 'vapes', 'e-liquid']::text[],
     ARRAY['Customs and Excise Division', 'Ministry of Trade and Industry (sample reference)']::text[],
     ARRAY['Import licence for tobacco products where required (sample reference)']::text[],
     'Tobacco products are restricted and attract excise duty.',
     ARRAY['Check whether an import licence is required.', 'Budget for customs duty, excise duty and VAT.']::text[], 15),
    ('tt-import-sample', 'used-tyres', 'Used or retreaded tyres', 'restricted',
     ARRAY['4012']::text[],
     ARRAY['used tyre', 'used tyres', 'used tire', 'used tires', 'retreaded tyre', 'retreaded tyres', 'retreaded tire', 'retreaded tires', 'second hand tyres', 'second-hand tyres']::text[],
     ARRAY['Ministry of Trade and Industry (sample reference)', 'Customs and Excise Division']::text[],
     ARRAY['Import licence where required (sample reference)']::text[],
     'Used and retreaded tyres are restricted.',
     ARRAY['Check licensing requirements before shipment.']::text[], 16),
    ('tt-import-sample', 'left-hand-drive', 'Left-hand drive vehicles', 'restricted',
     '{}'::text[],
     ARRAY['left hand drive', 'left-hand drive', 'lhd vehicle', 'lhd car']::text[],
     ARRAY['Ministry of Trade and Industry (sample reference)', 'Licensing Authority (sample reference)']::text[],
     ARRAY['Import approval for left-hand drive vehicles where permitted (sample reference)']::text[],
     'Left-hand drive vehicles are restricted.',
     ARRAY['Confirm whether the vehicle may be imported and what approval is needed.']::text[], 17),
    ('tt-import-sample', 'used-goods', 'Used clothing and household goods', 'review',
     ARRAY['6309']::text[],
     ARRAY['used clothing', 'second hand clothing', 'second-hand clothing', 'used clothes', 'second hand clothes', 'used household goods']::text[],
     ARRAY['Ministry of Trade and Industry (sample reference)', 'Customs and Excise Division']::text[],
     '{}'::text[],
     'Used clothing and household goods may be subject to conditions; check before shipping.',
     ARRAY['Confirm the conditions that apply to used goods before shipment.']::text[], 18)
ON CONFLICT (ruleset_id, id) DO UPDATE SET
    title = EXCLUDED.title,
    outcome = EXCLUDED.outcome,
    hs_prefixes = EXCLUDED.hs_prefixes,
    keywords = EXCLUDED.keywords,
    agencies = EXCLUDED.agencies,
    permits = EXCLUDED.permits,
    summary = EXCLUDED.summary,
    checklist = EXCLUDED.checklist,
    sort_order = EXCLUDED.sort_order;

COMMIT;
