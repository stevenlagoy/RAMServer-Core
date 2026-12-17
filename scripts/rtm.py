#!/usr/bin/env python3
"""Validate, inspect, and export the repository-backed RAMServer-Core RTM."""
from __future__ import annotations
import argparse, csv, re, sys
from pathlib import Path
import yaml
import glob
from openpyxl import Workbook
from openpyxl.styles import Font, PatternFill, Alignment
from openpyxl.utils import get_column_letter

ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / "docs" / "RTM"
FILES = {"requirements": DATA / "requirements.yaml", "test-cases": DATA / "test-cases.yaml", "gaps": DATA / "gaps.yaml"}

def load_records(kind):
    with FILES[kind].open(encoding="utf-8") as f:
        doc = yaml.safe_load(f) or {}
    if doc.get("schema_version") != 1 or not isinstance(doc.get("records"), list):
        raise ValueError(f"{FILES[kind]} must contain schema_version: 1 and a records list")
    return doc["records"]

def all_data(): return {k: load_records(k) for k in FILES}
def ids(records): return {r.get("id") for r in records}
def validate(data):
    errors=[]
    req_ids=ids(data["requirements"]); test_ids=ids(data["test-cases"]); gap_ids=ids(data["gaps"])
    for kind, records in data.items():
        seen=set()
        for i,r in enumerate(records,1):
            rid=r.get("id")
            if not rid: errors.append(f"{kind}[{i}] has no id")
            elif rid in seen: errors.append(f"{kind}: duplicate id {rid}")
            seen.add(rid)
            if not r.get("summary" if kind=="requirements" else "title" if kind=="test-cases" else "description"):
                errors.append(f"{kind} {rid}: missing primary description")
    for r in data["requirements"]:
        for tid in r.get("test_ids") or []:
            if tid not in test_ids: errors.append(f"{r['id']}: unknown test id {tid}")
    for t in data["test-cases"]:
        for rid in t.get("requirement_ids") or []:
            if rid not in req_ids: errors.append(f"{t['id']}: unknown requirement id {rid}")
        gid=t.get("gap_id")
        if gid and gid not in gap_ids: errors.append(f"{t['id']}: unknown gap id {gid}")
    for g in data["gaps"]:
        for rid in g.get("requirement_ids") or []:
            if rid not in req_ids: errors.append(f"{g['id']}: unknown requirement id {rid}")
    return errors


def check_tests(data):
    errors = []
    warnings = []

    for t in data["test-cases"]:
        if not str(t.get("id", "")).startswith("UT-"):
            continue

        test_id = t["id"]
        rel = t.get("repository_path")

        if not rel:
            errors.append(f"{test_id}: automated test has no repository_path")
            continue

        paths = [x.strip() for x in str(rel).split(";") if x.strip()]
        sources = []
        missing_paths = []

        for relpath in paths:
            matches = glob.glob(str(ROOT / relpath), recursive=True)
            if not matches:
                missing_paths.append(relpath)
                continue

            for match in matches:
                path = Path(match)
                if path.is_file():
                    try:
                        sources.append(
                            path.read_text(encoding="utf-8", errors="replace")
                        )
                    except OSError as exc:
                        errors.append(
                            f"{test_id}: cannot read {relpath}: {exc}"
                        )

        for relpath in missing_paths:
            errors.append(f"{test_id}: repository path does not exist: {relpath}")

        combined = "\n".join(sources)

        names = t.get("test_names_or_procedure") or []
        if isinstance(names, str):
            names = [x.strip() for x in names.split(";") if x.strip()]

        for name in names:
            # Descriptive procedures and evidence requirements are not
            # Go test function names. Only check explicitly named functions.
            if not re.fullmatch(
                r"(?:Test|Benchmark|Fuzz)[A-Za-z0-9_]+", name
            ):
                warnings.append(
                    f"{test_id}: manual or descriptive evidence not "
                    f"automatically checked: {name}"
                )
                continue

            pattern = (
                r"\bfunc\s+(?:\([^)]*\)\s*)?"
                + re.escape(name)
                + r"\s*\("
            )

            if not re.search(pattern, combined):
                errors.append(
                    f"{test_id}: test function {name} not found "
                    f"in listed source files"
                )

    return errors, warnings

def flatten(v):
    if isinstance(v,list): return "; ".join(str(x) for x in v)
    if isinstance(v,dict): return yaml.safe_dump(v,sort_keys=False).strip()
    return "" if v is None else str(v)

def export_csv(data,outdir):
    outdir.mkdir(parents=True,exist_ok=True)
    for kind,records in data.items():
        fields=[]
        for r in records:
            for k in r:
                if k not in fields: fields.append(k)
        with (outdir/f"{kind}.csv").open("w",newline="",encoding="utf-8-sig") as f:
            w=csv.DictWriter(f,fieldnames=fields, lineterminator="\n"); w.writeheader()
            for r in records: w.writerow({k:flatten(r.get(k)) for k in fields})

def export_xlsx(data,path):
    path.parent.mkdir(parents=True,exist_ok=True); wb=Workbook(); wb.remove(wb.active) # type: ignore
    titles={"requirements":"Requirements","test-cases":"Test Cases","gaps":"Defects & Gaps"}
    for kind,records in data.items():
        ws=wb.create_sheet(titles[kind]); fields=[]
        for r in records:
            for k in r:
                if k not in fields: fields.append(k)
        ws.append(fields)
        for cell in ws[1]:
            cell.font=Font(bold=True,color="FFFFFF"); cell.fill=PatternFill("solid",fgColor="243B53"); cell.alignment=Alignment(wrap_text=True,vertical="top")
        for r in records: ws.append([flatten(r.get(k)) for k in fields])
        ws.freeze_panes="A2"; ws.auto_filter.ref=ws.dimensions
        for col in ws.columns:
            letter=get_column_letter(col[0].column)
            width=min(max(max(len(str(c.value or "")) for c in col)+2,12),55)
            ws.column_dimensions[letter].width=width
        for row in ws.iter_rows(min_row=2):
            for cell in row: cell.alignment=Alignment(wrap_text=True,vertical="top")
    wb.save(path)

def summary(data):
    print(f"Requirements: {len(data['requirements'])} ({sum(str(r['id']).startswith('FR-') for r in data['requirements'])} FR, {sum(str(r['id']).startswith('NFR-') for r in data['requirements'])} NFR)")
    print(f"Test cases:   {len(data['test-cases'])} ({sum(str(r['id']).startswith('UT-') for r in data['test-cases'])} UT, {sum(str(r['id']).startswith('AC-') for r in data['test-cases'])} AC)")
    print(f"Gaps:         {len(data['gaps'])}")
    from collections import Counter
    print("Requirement verification:", dict(Counter(r.get("verification_status") or "Unspecified" for r in data['requirements'])))
    print("Test execution:", dict(Counter(r.get("execution_result") or "Unspecified" for r in data['test-cases'])))

def main():
    p=argparse.ArgumentParser(description=__doc__); sub=p.add_subparsers(dest="command",required=True)
    for cmd in ("validate","check-tests","summary"): sub.add_parser(cmd)
    c=sub.add_parser("export-csv"); c.add_argument("--output-dir",type=Path,default=Path("build/RTM/csv"))
    x=sub.add_parser("export-xlsx"); x.add_argument("--output",type=Path,default=Path("build/RTM/RAMServer-Core-RTM.xlsx"))
    a=p.parse_args(); data=all_data()
    if a.command in ("validate","check-tests"):
        errors=validate(data)
        if a.command == "check-tests":
            test_errors, test_warnings = check_tests(data)
            errors.extend(test_errors)
            for warning in test_warnings:
                print(f"WARNING: {warning}", file=sys.stderr)
        if a.command=="validate":
            for g in data["gaps"]:
                for rid in g.get("unresolved_requirement_ids") or []:
                    print(f"WARNING: {g['id']}: unresolved requirement reference {rid}",file=sys.stderr)
        if errors:
            print("RTM validation failed:",file=sys.stderr)
            for e in errors: print(f"- {e}",file=sys.stderr)
            return 1
        print("RTM checks passed."); return 0
    if a.command=="summary": summary(data)
    elif a.command=="export-csv": export_csv(data,(ROOT/a.output_dir).resolve() if not a.output_dir.is_absolute() else a.output_dir); print(f"CSV exports written to {a.output_dir}")
    elif a.command=="export-xlsx": export_xlsx(data,(ROOT/a.output).resolve() if not a.output.is_absolute() else a.output); print(f"Excel export written to {a.output}")
    return 0
if __name__=="__main__": raise SystemExit(main())
