-- Version 1 of the qualifications topology (ADR 0011 decision 12): the
-- client's lists of December 2026, published, made by no user; nobody holds
-- any of it yet. internal/competence/topology/seed.json is the same body
-- (TestMigrationSeedIsTheSeed), which the API's start-up writes into a
-- database emptied by TRUNCATE users CASCADE.

INSERT INTO competence.topology_versions (number, state, note, body, created_at, updated_at, published_at)
VALUES (1, 'published', 'seeded by migration', $seed$
{
  "format": "ppe.topology.v1",
  "groups": [
    {
      "code": "positions",
      "labels": {
        "en": "Positions"
      },
      "description": {
        "en": "The trades a person works in; each is Main or Additional, exactly one Main."
      },
      "choice": "many",
      "min": 0,
      "top": true,
      "record": false,
      "groups": [],
      "tags": [
        "pipefitter",
        "steel_fitter",
        "welder",
        "hvac",
        "electrician"
      ],
      "retired": false
    },
    {
      "code": "welding",
      "labels": {
        "en": "Welding Capability"
      },
      "description": {
        "en": "One combination a person can weld. Search matches Process, Scope and Material inside one record."
      },
      "choice": "many",
      "min": 0,
      "top": true,
      "record": true,
      "groups": [
        "process",
        "scope",
        "material"
      ],
      "tags": [],
      "retired": false
    },
    {
      "code": "other",
      "labels": {
        "en": "Other Skills"
      },
      "description": {
        "en": "General skills anyone may hold, ticked only when held."
      },
      "choice": "many",
      "min": 0,
      "top": true,
      "record": false,
      "groups": [
        "cutting",
        "systems",
        "pipes",
        "driving",
        "leadership"
      ],
      "tags": [],
      "retired": false
    },
    {
      "code": "level",
      "labels": {
        "en": "Level"
      },
      "description": {
        "en": "How independently the person works, chosen separately for each position that opens it; 1st is the highest: works alone."
      },
      "choice": "one",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "l1",
        "l15",
        "l2"
      ],
      "retired": false
    },
    {
      "code": "pf_skills",
      "labels": {
        "en": "Pipefitter Skills"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "isometric",
        "tack_welding"
      ],
      "retired": false
    },
    {
      "code": "methods",
      "labels": {
        "en": "Methods"
      },
      "description": {
        "en": "How the person tack welds. MMA, MIG/MAG and TIG are the same tags as in Welding Capability › Process."
      },
      "choice": "many",
      "min": 1,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "mma",
        "mig_mag",
        "tig"
      ],
      "retired": false
    },
    {
      "code": "work_type",
      "labels": {
        "en": "Work Type"
      },
      "description": {
        "en": "The kind of steel work; shown before Level on the card."
      },
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "repair",
        "newbuild",
        "construction"
      ],
      "retired": false
    },
    {
      "code": "sf_skills",
      "labels": {
        "en": "Steel Fitter Skills"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "drawings"
      ],
      "retired": false
    },
    {
      "code": "process",
      "labels": {
        "en": "Process"
      },
      "description": {
        "en": "MIG/MAG, TIG and MMA are the same tags as in Tack Welding Methods."
      },
      "choice": "one",
      "min": 1,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "mig_mag",
        "tig",
        "mma"
      ],
      "retired": false
    },
    {
      "code": "scope",
      "labels": {
        "en": "Scope"
      },
      "description": {
        "en": "Plate, pipe or both."
      },
      "choice": "many",
      "min": 1,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "plate",
        "pipe"
      ],
      "retired": false
    },
    {
      "code": "material",
      "labels": {
        "en": "Material"
      },
      "description": {
        "en": "Optional: recorded when known."
      },
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "black",
        "stainless",
        "cunife",
        "aluminum",
        "plastic"
      ],
      "retired": false
    },
    {
      "code": "cutting",
      "labels": {
        "en": "Cutting and working"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "gas_torch",
        "gouging"
      ],
      "retired": false
    },
    {
      "code": "systems",
      "labels": {
        "en": "Systems"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "hydraulics"
      ],
      "retired": false
    },
    {
      "code": "pipes",
      "labels": {
        "en": "Pipes and plastic"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "pvc",
        "plastic_welding"
      ],
      "retired": false
    },
    {
      "code": "driving",
      "labels": {
        "en": "Driving"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "driving"
      ],
      "retired": false
    },
    {
      "code": "leadership",
      "labels": {
        "en": "Leadership"
      },
      "description": {},
      "choice": "many",
      "min": 0,
      "top": false,
      "record": false,
      "groups": [],
      "tags": [
        "team_lead"
      ],
      "retired": false
    }
  ],
  "tags": [
    {
      "code": "pipefitter",
      "labels": {
        "en": "Pipefitter"
      },
      "description": {},
      "opens": [
        "level",
        "pf_skills"
      ],
      "retired": false
    },
    {
      "code": "steel_fitter",
      "labels": {
        "en": "Steel Fitter"
      },
      "description": {},
      "opens": [
        "work_type",
        "level",
        "sf_skills"
      ],
      "retired": false
    },
    {
      "code": "welder",
      "labels": {
        "en": "Welder"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "hvac",
      "labels": {
        "en": "HVAC"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "electrician",
      "labels": {
        "en": "Electrician"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "l1",
      "labels": {
        "en": "1st"
      },
      "description": {
        "en": "Works alone."
      },
      "opens": [],
      "retired": false
    },
    {
      "code": "l15",
      "labels": {
        "en": "1.5"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "l2",
      "labels": {
        "en": "2nd"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "isometric",
      "labels": {
        "en": "Iso Drawing"
      },
      "description": {
        "en": "Reads isometric drawings."
      },
      "opens": [],
      "retired": false
    },
    {
      "code": "tack_welding",
      "labels": {
        "en": "Tack Welding"
      },
      "description": {
        "en": "Short welds that hold parts in place before the full weld."
      },
      "opens": [
        "methods"
      ],
      "retired": false
    },
    {
      "code": "mma",
      "labels": {
        "en": "MMA"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "mig_mag",
      "labels": {
        "en": "MIG/MAG"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "tig",
      "labels": {
        "en": "TIG"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "repair",
      "labels": {
        "en": "Repair"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "newbuild",
      "labels": {
        "en": "Newbuild"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "construction",
      "labels": {
        "en": "Construction"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "drawings",
      "labels": {
        "en": "Drawings"
      },
      "description": {
        "en": "Reads drawings."
      },
      "opens": [],
      "retired": false
    },
    {
      "code": "plate",
      "labels": {
        "en": "Plate"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "pipe",
      "labels": {
        "en": "Pipe"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "black",
      "labels": {
        "en": "Black"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "stainless",
      "labels": {
        "en": "Stainless"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "cunife",
      "labels": {
        "en": "CuNiFe"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "aluminum",
      "labels": {
        "en": "Aluminum"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "plastic",
      "labels": {
        "en": "Plastic"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "gas_torch",
      "labels": {
        "en": "Gas Torch"
      },
      "description": {
        "en": "Cutting with a gas torch."
      },
      "opens": [],
      "retired": false
    },
    {
      "code": "gouging",
      "labels": {
        "en": "Gouging"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "hydraulics",
      "labels": {
        "en": "Hydraulics"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "pvc",
      "labels": {
        "en": "PVC Pipe Installation"
      },
      "description": {
        "en": "Installing PVC plastic pipes."
      },
      "opens": [],
      "retired": false
    },
    {
      "code": "plastic_welding",
      "labels": {
        "en": "Plastic Welding"
      },
      "description": {
        "en": "Welding plastic; not the same as installing pipes."
      },
      "opens": [],
      "retired": false
    },
    {
      "code": "driving",
      "labels": {
        "en": "Driving"
      },
      "description": {},
      "opens": [],
      "retired": false
    },
    {
      "code": "team_lead",
      "labels": {
        "en": "Team Lead"
      },
      "description": {},
      "opens": [],
      "retired": false
    }
  ],
  "layout": {}
}
$seed$::jsonb, now(), now(), now());
