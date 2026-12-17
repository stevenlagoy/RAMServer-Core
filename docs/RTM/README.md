# Requirements Traceability Matrix (RTM)

The YAML files in this directory are the canonical source of RTM data. CSV and Excel files are generated exports. Edit the YAML files rather than modifying exported files directly.

## Files

- `requirements.yaml`: Functional and nonfunctional requirements, including ownership, scope, linked test IDs, implementation assessments, verification status, and migration provenance.
- `test-cases.yaml`: Automated unit/integration test groups (`UT-*`) and manual acceptance cases (`AC-*`), including linked requirements and execution evidence.
- `gaps.yaml`: Tracked implementation and verification gaps, including owners, priorities, decisions, and supporting evidence.

## Prerequisites

- Python 3.10 or newer
- Dependencies listed in `scripts/requirements-rtm.txt`

Install dependencies from the repository root:

```sh
python -m pip install -r scripts/requirements-rtm.txt
```

## Commands

Run commands from the repository root.

### Validate the RTM

```sh
python scripts/rtm.py validate
```

Checks YAML structure and referential consistency, including required fields, stable IDs, and valid relationships.

### Check automated test references

```sh
python scripts/rtm.py check-tests
```

Checks repository paths and Go test, benchmark, and fuzz function names referenced by automated `UT-*` records.

Manual acceptance cases (`AC-*`) are not expected to have Go test functions. The command may report warnings for descriptive or manually verified evidence that cannot be checked automatically. These warnings do not necessarily indicate invalid RTM data.

The command reports missing references; it does not modify YAML records or change verification status.

### Display an RTM summary

```sh
python scripts/rtm.py summary
```

Displays aggregate counts and traceability information for requirements, test cases, and tracked gaps.

### Generate CSV exports

```sh
python scripts/rtm.py export-csv --output-dir build/rtm/csv
```

Generates CSV exports for requirements, test cases, and gaps.

### Generate the Excel workbook

```sh
python scripts/rtm.py export-xlsx --output build/rtm/RAMServer-Core-RTM.xlsx
```

Generates the consolidated Excel workbook.

Regenerate exports after changing YAML source files. Review the generated changes and commit updated exports alongside the YAML changes.

## Cross-platform wrappers

Convenience wrappers are provided for contributors who prefer platform-specific command entry points. Both delegate to `scripts/rtm.py` and do not maintain separate RTM logic.

**PowerShell:**

```powershell
.\scripts\rtm.ps1 validate
.\scripts\rtm.ps1 check-tests
.\scripts\rtm.ps1 summary
.\scripts\rtm.ps1 export-csv
.\scripts\rtm.ps1 export-xlsx
```

**Bash:**

```bash
chmod +x scripts/rtm.sh
./scripts/rtm.sh validate
./scripts/rtm.sh check-tests
./scripts/rtm.sh summary
./scripts/rtm.sh export-csv
./scripts/rtm.sh export-xlsx
```

Install the Python dependencies before using either wrapper. Both accept the same commands and arguments as `rtm.py`.

## Verification semantics

The RTM distinguishes implementation assessment, requirement verification, and test execution:

- `implementation_assessment` describes the current assessment of implementation evidence.
- `verification_status` records the explicit requirement-level verification decision.
- `execution_result` records the latest recorded execution result for a test case.

A linked test existing or passing does not automatically verify a requirement. Verification requires an explicit assessment supported by appropriate evidence.

RTM validation and reference checks do not rewrite YAML records, infer approval, or mark requirements as verified. A successful RTM check establishes data consistency and reference validity, not that every requirement has been implemented or verified.

## CI integration

The **RTM validation** GitHub Actions workflow runs on pushes to branches and pull requests targeting `main`. It:

1. Installs the RTM tooling dependencies.
2. Validates YAML structure and relationships.
3. Checks automated test references.
4. Regenerates the CSV and Excel exports.
5. Fails if regeneration produces differences in tracked files under `build/rtm/`.

If CI reports stale exports, regenerate them locally using the export commands above and commit the resulting changes.

The RTM workflow is separate from the application's Go and protocol CI checks. A passing RTM workflow does not establish that application tests pass, and passing application CI does not establish that the RTM data is current.

## Schema conventions

- Every record has a stable `id`.
- Relationships are represented as YAML lists of IDs.
- Empty optional values are represented as `null`.
- Multi-valued references are represented as lists.
- Dates remain strings to preserve historical workbook values without assuming a timezone.

When adding or changing records, preserve stable IDs and update affected relationships. Avoid changing historical values unless the change is intentional and supported by evidence.

## Migration provenance

The initial records were migrated from `RAMServer-Core-RTM-Deliverables.xlsx`.

Original wording, owners, status labels, notes, and source descriptions are retained as far as represented in the workbook. Review the YAML diff before merging migration changes. Migration alone does not imply approval of unresolved scope decisions or verification of requirements.