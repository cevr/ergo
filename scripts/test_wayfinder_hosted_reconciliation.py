#!/usr/bin/env python3
"""Causal controls for the durable hosted run-binding reconciliation."""

from __future__ import annotations

import copy
import hashlib
import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Any, Callable

import wayfinder_migration as migration


ROOT = Path(__file__).resolve().parents[1]
ARTIFACT_PATH = ROOT / "docs" / "wayfinder" / "hosted-run-reconciliation.json"
ACCEPTED_COMMIT = "4627f414414cc964840b53894b7161482687de69"
ACCEPTED_TREE = "ff2e8954a6063772b5fcd7dee9abc9929b58613c"


def require(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def sha256_bytes(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def read_verified_json(path: Path, expected_sha256: str) -> tuple[Any, str]:
    require(path.is_file(), f"missing durable evidence file: {path}")
    raw = path.read_bytes()
    actual_sha256 = sha256_bytes(raw)
    require(actual_sha256 == expected_sha256, f"evidence bytes changed: {path}")
    try:
        return json.loads(raw.decode("utf-8")), actual_sha256
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise AssertionError(f"evidence is not valid JSON: {path}") from error


def validate_native_receipt(receipt: Any, expected_endpoint: str) -> None:
    require(isinstance(receipt, dict), "native receipt must be an object")
    require(receipt.get("method") == "GET", "native receipt method changed")
    require(receipt.get("endpoint") == expected_endpoint, "native receipt endpoint changed")
    require(receipt.get("exit") == 0, "native GET did not exit successfully")
    require(receipt.get("sourceCommit") == ACCEPTED_COMMIT, "native receipt source commit changed")
    require(receipt.get("sourceTree") == ACCEPTED_TREE, "native receipt source tree changed")


def validate_hosted_evidence(
    artifact: dict[str, Any],
    issue_response: Any,
    issue_response_sha256: str,
    issue_receipt: Any,
    parent_response: Any,
    parent_response_sha256: str,
    parent_receipt: Any,
) -> None:
    hosted_issue = artifact["hosted"]["issue"]
    hosted_parent = artifact["hosted"]["parent"]
    validate_native_receipt(issue_receipt, "repos/cevr/effra/issues/73")
    validate_native_receipt(parent_receipt, "repos/cevr/effra/issues/1/sub_issues?per_page=100")
    require(
        issue_response_sha256 == issue_receipt["responseSha256"],
        "issue response bytes do not match native GET receipt",
    )
    require(
        parent_response_sha256 == parent_receipt["responseSha256"],
        "parent response bytes do not match native GET receipt",
    )
    require(issue_receipt["responseSha256"] == hosted_issue["nativeGET"]["responseSha256"], "issue response binding changed")
    require(parent_receipt["responseSha256"] == hosted_parent["nativeGET"]["responseSha256"], "parent response binding changed")
    require(isinstance(issue_response, dict), "issue GET response must be an object")
    require(issue_response.get("number") == 73, "issue GET number changed")
    require(issue_response.get("id") == 5767369413, "issue GET ID changed")
    require(issue_response.get("html_url") == hosted_issue["url"], "issue GET URL changed")
    require(issue_response.get("title") == hosted_issue["title"], "issue GET title changed")
    require(issue_response.get("state") == hosted_issue["state"], "issue GET state changed")
    require(isinstance(issue_response.get("body"), str), "issue GET body missing")
    require(sha256_bytes(issue_response["body"].encode("utf-8")) == hosted_issue["bodySha256"], "issue body binding changed")
    require(isinstance(parent_response, list), "parent GET response must be an array")
    members = [item for item in parent_response if isinstance(item, dict) and item.get("number") == 73]
    require(len(members) == 1, "parent GET must contain exactly one issue-73 member")
    member = members[0]
    require(member.get("id") == hosted_issue["issueId"], "parent member issue ID changed")
    require(member.get("html_url") == hosted_issue["url"], "parent member issue URL changed")
    require(member.get("parent_issue_url") == hosted_parent["apiUrl"], "parent inverse URL changed")
    require(member.get("number") == hosted_issue["number"], "parent member issue number changed")


def validate_original_verifier(artifact: dict[str, Any], verifier: Any) -> None:
    original = artifact["scope"]["originalWave"]
    require(isinstance(verifier, dict), "original verifier must be an object")
    require(verifier.get("sourceCommit") == ACCEPTED_COMMIT, "original verifier source commit changed")
    require(verifier.get("sourceTree") == ACCEPTED_TREE, "original verifier source tree changed")
    require(len(verifier.get("actualHostedIdentities", {})) == original["canonicalIssues"], "original identity count changed")
    require(verifier.get("nativeParentRelationships") == 70, "original parent edge count changed")
    require(verifier.get("nativeBlockerRelationships") == 113, "original blocker edge count changed")
    require(verifier.get("resolutionComments") == original["resolutionComments"], "original comment count changed")
    require(verifier.get("sourceClosedFiniteHistories") == original["finiteHistoricalClosures"], "original closure count changed")
    require(verifier.get("administrativeDuplicateClosedSeparately") == original["administrativeDuplicate"]["issueNumber"], "duplicate closure binding changed")
    require(verifier.get("pendingPublicSourcePathReferences") == 12, "pending source references changed")
    require(verifier.get("sourcePayloadRelationshipStatus") == "unverified; hosted verification evidence is separate", "original relationship boundary changed")
    require(verifier.get("benchmarks") == "not run", "original benchmark boundary changed")
    require(verifier.get("fullImplementationGoal") == "active", "original goal status changed")


def expect_failure(label: str, operation: Callable[[], None]) -> None:
    try:
        operation()
    except (AssertionError, KeyError, TypeError, ValueError, json.JSONDecodeError):
        return
    raise AssertionError(f"negative control unexpectedly passed: {label}")


def write_scratch_git_pointer(source_root: Path, scratch: Path) -> None:
    result = subprocess.run(
        ["git", "-C", str(source_root), "rev-parse", "--absolute-git-dir"],
        check=False,
        capture_output=True,
        text=True,
    )
    require(result.returncode == 0, f"source Git metadata unavailable: {result.stderr.strip()}")
    git_dir = Path(result.stdout.strip())
    require(git_dir.is_absolute() and git_dir.exists(), f"source Git directory unavailable: {git_dir}")
    (scratch / ".git").write_text(f"gitdir: {git_dir}\n", encoding="utf-8")


def expect_rehashed_response_rejection(side: str) -> None:
    response_relative = (
        "docs/wayfinder/receipts/issue-73-get.response.json"
        if side == "issue"
        else "docs/wayfinder/receipts/map-sub-issues-get.response.json"
    )
    label = f"rehashed {side} response with unchanged native receipt"
    with tempfile.TemporaryDirectory(prefix="wayfinder-hosted-reconciliation-") as temporary:
        scratch = Path(temporary)
        shutil.copytree(ROOT / "docs" / "wayfinder", scratch / "docs" / "wayfinder")
        shutil.copytree(ROOT / "docs" / "research", scratch / "docs" / "research")
        (scratch / "scripts").mkdir()
        shutil.copy2(ROOT / "scripts" / "wayfinder_migration.py", scratch / "scripts" / "wayfinder_migration.py")
        write_scratch_git_pointer(ROOT, scratch)
        response_path = scratch / response_relative
        response = json.loads(response_path.read_text(encoding="utf-8"))
        if side == "issue":
            response["updated_at"] = "2099-01-01T00:00:00Z"
        else:
            member = next(item for item in response if item.get("number") == 73)
            member["updated_at"] = "2099-01-01T00:00:00Z"
        response_bytes = (json.dumps(response, ensure_ascii=False) + "\n").encode("utf-8")
        response_path.write_bytes(response_bytes)

        artifact_path = scratch / "docs" / "wayfinder" / "hosted-run-reconciliation.json"
        artifact = json.loads(artifact_path.read_text(encoding="utf-8"))
        evidence = next(
            item
            for item in artifact["localSource"]["portableEvidence"]["files"]
            if item["path"] == response_relative
        )
        evidence["sha256"] = sha256_bytes(response_bytes)
        artifact_path.write_text(json.dumps(artifact, indent=2) + "\n", encoding="utf-8")

        original_root = ROOT
        original_artifact_path = ARTIFACT_PATH
        globals()["ROOT"] = scratch
        globals()["ARTIFACT_PATH"] = artifact_path
        try:
            try:
                check(run_rehashed_controls=False, run_ordinary_clone=False)
            except AssertionError as error:
                require(
                    "bytes do not match native GET receipt" in str(error),
                    f"{label} rejected for unrelated reason: {error}",
                )
            else:
                raise AssertionError(f"negative control unexpectedly passed: {label}")
        finally:
            globals()["ROOT"] = original_root
            globals()["ARTIFACT_PATH"] = original_artifact_path


def expect_ordinary_clone_check() -> None:
    with tempfile.TemporaryDirectory(prefix="wayfinder-hosted-reconciliation-clone-") as temporary:
        clone = Path(temporary) / "ordinary-clone"
        result = subprocess.run(
            ["git", "clone", "--shared", "--no-checkout", str(ROOT), str(clone)],
            check=False,
            capture_output=True,
            text=True,
        )
        require(result.returncode == 0, f"ordinary clone failed: {result.stderr.strip()}")
        for command in (
            ["git", "-c", "core.hooksPath=/dev/null", "sparse-checkout", "init", "--cone"],
            ["git", "sparse-checkout", "set", "docs", "scripts"],
            ["git", "-c", "core.hooksPath=/dev/null", "checkout", "--detach", "HEAD"],
        ):
            result = subprocess.run(command, cwd=clone, check=False, capture_output=True, text=True)
            require(result.returncode == 0, f"ordinary clone setup failed: {' '.join(command)}: {result.stderr.strip()}")
        environment = os.environ.copy()
        environment["EFFRA_SKIP_ORDINARY_CLONE"] = "1"
        result = subprocess.run(
            ["python3", "-B", "scripts/test_wayfinder_hosted_reconciliation.py"],
            cwd=clone,
            env=environment,
            check=False,
            capture_output=True,
            text=True,
        )
        require(
            result.returncode == 0,
            f"ordinary clone checker failed ({result.returncode}): {result.stderr.strip()}",
        )


def check(*, run_rehashed_controls: bool = True, run_ordinary_clone: bool = True) -> None:
    artifact = json.loads(ARTIFACT_PATH.read_text(encoding="utf-8"))
    require(artifact["sourceSubject"]["commit"] == ACCEPTED_COMMIT, "extension base commit changed")
    require(artifact["sourceSubject"]["tree"] == ACCEPTED_TREE, "extension base tree changed")
    require(artifact["sourceSubject"]["role"].startswith("accepted preparation/source base"), "extension base role missing")
    require(artifact["sourceSubject"]["containsExtensionBytes"] is False, "base incorrectly contains extension bytes")

    rows = migration.issue_snapshot(ROOT)
    mapping = migration.load_mapping(ROOT / "docs" / "wayfinder" / "hosted-identities.json", rows)
    input_snapshot = migration.canonical_input_manifest(ROOT, rows, mapping)
    payloads = migration.build_payloads(ROOT, rows, mapping, input_snapshot)
    migration.validate_payloads(ROOT, rows, mapping, input_snapshot, payloads)

    require(len(rows) == 72, "local issue count changed")
    require(len(payloads["edges"]["items"]) == 184, "native edge count changed")
    run_row = next(row for row in rows if row["metadata"]["id"] == "run-binding")
    body, comments = migration.split_issue_content(run_row)
    require(comments == [], "open research issue unexpectedly has resolution comments")
    hosted_body = "<!-- effra-wayfinder-id: run-binding -->\n\n" + body
    require(sha256_bytes(hosted_body.encode("utf-8")) == artifact["hosted"]["issue"]["bodySha256"], "local body hash changed")
    require(run_row["sourceSha256"] == artifact["localSource"]["issueMirror"]["sha256"], "local mirror source bytes changed")

    identity = migration.identity_index(mapping)["run-binding"]
    hosted_issue = artifact["hosted"]["issue"]
    require(identity["hostedIssueNumber"] == hosted_issue["number"] == 73, "mapped issue number changed")
    require(identity["hostedIssueId"] == hosted_issue["issueId"] == 5767369413, "mapped issue ID changed")
    require(identity["hostedBodySha256"] == hosted_issue["bodySha256"], "mapped body hash changed")

    edge = next(
        item
        for item in payloads["edges"]["items"]
        if item["parentLocalId"] == "map" and item["childLocalId"] == "run-binding" and item["kind"] == "parent"
    )
    require(edge["relationshipStatus"] == "unverified", "preparer promoted relation status")
    require(edge["relationshipReceipt"] is None, "preparer fabricated relation receipt")
    require(artifact["transport"]["preparerEdge"]["relationshipReceipt"] is None, "artifact promoted relation receipt")
    require(artifact["transport"]["preparerEdge"]["relationshipStatus"] == "unverified", "artifact promoted relation status")

    counts = artifact["scope"]
    original = counts["originalWave"]
    require("portable original-hosted-verification-final.json" in original["stateClosureEdgeAuthority"], "original state authority missing")
    require(original["canonicalIssues"] == 71, "original wave issue count changed")
    require(original["nativeEdges"] == 183, "original wave edge count changed")
    require(original["finiteHistoricalClosures"] == 17, "original wave closure count changed")
    require(original["administrativeDuplicate"]["issueNumber"] == 63, "duplicate issue changed")
    require(not original["administrativeDuplicate"]["countsAsHistoricalCompletion"], "duplicate became completion")
    require(counts["extension"]["canonicalIssuesAfterAddition"] == len(rows), "extension issue count changed")
    require(counts["extension"]["nativeEdgesAfterAddition"] == len(payloads["edges"]["items"]), "extension edge count changed")
    require(counts["pendingPublicSourceReferences"] == 12, "pending source references changed")

    migration_files = artifact["localSource"]["migration"]
    require(sha256_bytes((ROOT / "docs/wayfinder/hosted-identities.json").read_bytes()) == artifact["localSource"]["mapping"]["sha256"], "mapping bytes changed")
    require(sha256_bytes((ROOT / "docs/research/generalized-run-binding.md").read_bytes()) == artifact["localSource"]["researchRecord"]["sha256"], "research record bytes changed")
    require(sha256_bytes((ROOT / migration_files["inputManifest"]["path"]).read_bytes()) == migration_files["inputManifest"]["fileSha256"], "input manifest bytes changed")
    require(input_snapshot["sha256"] == migration_files["inputManifest"]["canonicalContentSha256"], "input manifest canonical binding changed")
    require(sha256_bytes((ROOT / migration_files["manifest"]["path"]).read_bytes()) == migration_files["manifest"]["fileSha256"], "migration manifest bytes changed")
    for record in migration_files["payloads"].values():
        require(sha256_bytes((ROOT / record["path"]).read_bytes()) == record["sha256"], f"payload bytes changed: {record['path']}")

    portable = artifact["localSource"]["portableEvidence"]
    require(portable["safePublicJson"] is True, "portable evidence safety not recorded")
    evidence = {record["path"]: record for record in portable["files"]}
    issue_response_path = ROOT / "docs/wayfinder/receipts/issue-73-get.response.json"
    issue_receipt_path = ROOT / "docs/wayfinder/receipts/issue-73-get.receipt.json"
    parent_response_path = ROOT / "docs/wayfinder/receipts/map-sub-issues-get.response.json"
    parent_receipt_path = ROOT / "docs/wayfinder/receipts/map-sub-issues-get.receipt.json"
    verifier_path = ROOT / "docs/wayfinder/receipts/original-hosted-verification-final.json"
    issue_response, issue_response_sha256 = read_verified_json(issue_response_path, evidence[str(issue_response_path.relative_to(ROOT))]["sha256"])
    issue_receipt, _ = read_verified_json(issue_receipt_path, evidence[str(issue_receipt_path.relative_to(ROOT))]["sha256"])
    parent_response, parent_response_sha256 = read_verified_json(parent_response_path, evidence[str(parent_response_path.relative_to(ROOT))]["sha256"])
    parent_receipt, _ = read_verified_json(parent_receipt_path, evidence[str(parent_receipt_path.relative_to(ROOT))]["sha256"])
    verifier, _ = read_verified_json(verifier_path, evidence[str(verifier_path.relative_to(ROOT))]["sha256"])
    validate_hosted_evidence(
        artifact,
        issue_response,
        issue_response_sha256,
        issue_receipt,
        parent_response,
        parent_response_sha256,
        parent_receipt,
    )
    validate_original_verifier(artifact, verifier)

    # Each negative mutates evidence while leaving the expected counts and
    # source shape otherwise intact. A copied status/count flag is insufficient
    # proof when the bytes or endpoint relation no longer match.
    expect_failure("missing response", lambda: read_verified_json(issue_response_path.with_name("missing.json"), evidence[str(issue_response_path.relative_to(ROOT))]["sha256"]))
    tampered_response = copy.deepcopy(issue_response)
    tampered_response["body"] += "\nchanged"
    expect_failure(
        "tampered response body",
        lambda: validate_hosted_evidence(
            artifact,
            tampered_response,
            issue_response_sha256,
            issue_receipt,
            parent_response,
            parent_response_sha256,
            parent_receipt,
        ),
    )
    tampered_receipt = copy.deepcopy(issue_receipt)
    tampered_receipt["endpoint"] = "repos/cevr/effra/issues/72"
    expect_failure(
        "tampered receipt endpoint",
        lambda: validate_hosted_evidence(
            artifact,
            issue_response,
            issue_response_sha256,
            tampered_receipt,
            parent_response,
            parent_response_sha256,
            parent_receipt,
        ),
    )
    wrong_member = copy.deepcopy(parent_response)
    next(item for item in wrong_member if isinstance(item, dict) and item.get("number") == 73)["id"] = 5767369412
    expect_failure(
        "wrong parent member ID",
        lambda: validate_hosted_evidence(
            artifact,
            issue_response,
            issue_response_sha256,
            issue_receipt,
            wrong_member,
            parent_response_sha256,
            parent_receipt,
        ),
    )
    wrong_inverse = copy.deepcopy(parent_response)
    next(item for item in wrong_inverse if isinstance(item, dict) and item.get("number") == 73)["parent_issue_url"] = "https://github.com/cevr/effra/issues/2"
    expect_failure(
        "wrong inverse parent URL",
        lambda: validate_hosted_evidence(
            artifact,
            issue_response,
            issue_response_sha256,
            issue_receipt,
            wrong_inverse,
            parent_response_sha256,
            parent_receipt,
        ),
    )
    wrong_closure = copy.deepcopy(verifier)
    wrong_closure["sourceClosedFiniteHistories"] = 16
    expect_failure("changed original closure count", lambda: validate_original_verifier(artifact, wrong_closure))
    wrong_comments = copy.deepcopy(verifier)
    wrong_comments["resolutionComments"] = 23
    expect_failure("changed original comment count", lambda: validate_original_verifier(artifact, wrong_comments))
    wrong_source = copy.deepcopy(issue_receipt)
    wrong_source["sourceCommit"] = "0" * 40
    expect_failure(
        "changed source binding",
        lambda: validate_hosted_evidence(
            artifact,
            issue_response,
            issue_response_sha256,
            wrong_source,
            parent_response,
            parent_response_sha256,
            parent_receipt,
        ),
    )
    if run_rehashed_controls:
        expect_rehashed_response_rejection("issue")
        expect_rehashed_response_rejection("parent")
    if run_ordinary_clone and os.environ.get("EFFRA_SKIP_ORDINARY_CLONE") != "1":
        expect_ordinary_clone_check()


if __name__ == "__main__":
    check()
    print("wayfinder hosted reconciliation: byte, identity, inverse, and negative controls passed")
