# Nigeria jurisdiction reference data

## Imported hierarchy

Migration `0003_nigeria_jurisdictions.sql` imports only the reference hierarchy needed by ID-X:

- 36 states and the Federal Capital Territory (37 state/FCT records).
- 774 Local Government Areas (LGAs), each linked to its parent state/FCT.
- Stable reference codes from the source dataset, stored in `jurisdictions.code`.
- Verified status and an approved supporting-source record for the reference hierarchy.

No wards, polling units, officer records, agency commands, or personal data are imported.

## Data provenance and licence

The imported names, parent relationships, and reference codes come from the **Nigeria Administrative Divisions Dataset, release 2026.06**, maintained by Open Admin Data:

- Dataset repository: https://github.com/open-admin-data/nigeria-administrative-divisions
- State records: `data/all-state.json`
- LGA records: `data/all-lga.json`
- Dataset release: 2026-06-01
- Licence: Creative Commons Attribution 4.0 International (CC BY 4.0), as stated in the repository's `CITATION.cff`.

The dataset is attributed in the migration's `directory_sources` record. The imported data is reference geography, not an official endorsement of ID-X or proof of any officer's identity.

## Independent cross-check

The imported state and LGA totals were checked against the Independent National Electoral Commission (INEC) State Offices & Resident Electoral Commissioners directory:

https://www.inecnigeria.org/about/state-offices/

INEC's directory identifies 36 states and the FCT (37 offices), 774 LGA offices, and publishes the LGA count for each state/FCT. The 37 counts in the imported dataset were compared with the corresponding INEC counts; all matched. This includes Kano (44) and the FCT (6). The source dataset contains exactly 37 distinct state/FCT records and 774 distinct LGA records, with no duplicate LGA code or duplicate state/LGA pair.

The UN OCHA / Humanitarian Data Exchange Nigeria COD-AB catalogue independently describes the national administrative-boundary dataset as 37 Admin-1 units and 774 Admin-2 LGAs, and identifies the Office of the Surveyor General of the Federation of Nigeria among the source publishers:

https://data.humdata.org/dataset/cod-ab-nga

This additional catalogue is a corroborating reference for the national totals; the imported names and codes remain attributed to Open Admin Data as above.

## Database and API behaviour

- The seed is an additive, repeatable migration. It updates/inserts rows by parent and name, attaches the source record, and preserves the existing Nigeria country root.
- A unique partial index prevents duplicate Nigerian jurisdiction codes.
- The seed does not publish or enable any officer, agency, or command.
- Public selector endpoints return only verified rows whose supporting source is approved:
  - `GET /api/v1/jurisdictions/states`
  - `GET /api/v1/jurisdictions/states/{stateID}/lgas`
- Administrator command/officer forms use dependent State/FCT and LGA dropdowns. Selecting a state without an LGA stores the state ID; selecting an LGA stores the LGA ID.
- Jurisdiction selection remains optional when submitting a command or officer.

## Validation

The PostgreSQL integration test verifies migration idempotency, the 37/774 counts, verified status, and selector API behaviour, including 44 LGAs for Kano. CI runs these tests against a disposable PostgreSQL service.

No live database has been migrated. No live deployment or production data testing has been performed.
