#!/usr/bin/env python3
"""Causal controls for the offline Wayfinder migration preparer."""

from __future__ import annotations

import copy
import subprocess
import tempfile
import unittest
from pathlib import Path

import wayfinder_migration as migration


class WayfinderMigrationTests(unittest.TestCase):
    def test_historical_link_revision_rejects_current_only_target(self) -> None:
        with tempfile.TemporaryDirectory(prefix="wayfinder-migration-git-") as directory:
            root = Path(directory)
            source_path = root / "docs" / "wayfinder" / "issues" / "sample.md"
            source_path.parent.mkdir(parents=True)
            (root / "README.md").write_text("baseline\n", encoding="utf-8")
            run_git(root, "init", "-q")
            run_git(root, "add", "README.md")
            run_git(
                root,
                "-c",
                "user.name=Wayfinder test",
                "-c",
                "user.email=wayfinder-test@example.invalid",
                "commit",
                "-qm",
                "baseline",
            )
            revision = run_git(root, "rev-parse", "HEAD").strip()
            (root / "README.md").write_text("changed after baseline\n", encoding="utf-8")
            (root / "new.md").write_text("added after baseline\n", encoding="utf-8")

            unresolved: list[dict[str, str]] = []
            rendered = migration.rewrite_links(
                "[baseline](../../../README.md) [new](../../../new.md)",
                root=root,
                source_path=source_path,
                mapping={"identities": []},
                unresolved=unresolved,
                historical_revision=revision,
            )

            self.assertIn(f"{migration.HOSTED_ROOT}/blob/{revision}/README.md", rendered)
            self.assertIn("local-reference:new.md", rendered)
            self.assertEqual(
                unresolved,
                [
                    {
                        "kind": "path",
                        "source": "../../../new.md",
                        "path": "new.md",
                        "status": "unresolved",
                        "reason": "absent-at-historical-link-revision",
                        "historicalLinkCommit": revision,
                    }
                ],
            )

    def test_input_manifest_changes_for_changed_and_added_inputs(self) -> None:
        with tempfile.TemporaryDirectory(prefix="wayfinder-migration-input-") as directory:
            root = Path(directory)
            issue_directory = root / "docs" / "wayfinder" / "issues"
            issue_directory.mkdir(parents=True)
            (root / "scripts").mkdir()
            (root / "scripts" / "wayfinder_migration.py").write_text("fixture preparer\n", encoding="utf-8")
            write_issue(issue_directory / "one.md", "one", "One")
            rows = migration.issue_snapshot(root)
            mapping = {
                "schemaVersion": migration.SCHEMA_VERSION,
                "repository": migration.REPOSITORY,
                "historicalLinkRevision": dict(migration.HISTORICAL_LINK_REVISION),
                "mapLocalId": "one",
                "migrationStatus": "pending-first-hosted-publication",
                "localIssueCount": 1,
                "verifiedHostedCount": 0,
                "pendingHostedCount": 1,
                "identities": [
                    {
                        "localId": "one",
                        "localTitle": "One",
                        "hostedStatus": "pending",
                        "hostedIssueNumber": None,
                        "hostedIssueId": None,
                        "hostedUrl": None,
                        "hostedTitle": None,
                        "hostedState": None,
                        "hostedBodySha256": None,
                        "identityKind": "local-snapshot",
                    }
                ],
            }
            first = migration.canonical_input_manifest(root, rows, mapping)["sha256"]

            (issue_directory / "one.md").write_text(
                '<!-- {"id":"one","title":"One","status":"open","labels":[],"parent":null,"assignee":null,"blocked_by":[]} -->\n# One\nchanged\n',
                encoding="utf-8",
            )
            changed = migration.canonical_input_manifest(root, migration.issue_snapshot(root), mapping)["sha256"]
            self.assertNotEqual(first, changed)

            write_issue(issue_directory / "two.md", "two", "Two")
            added = migration.canonical_input_manifest(root, migration.issue_snapshot(root), mapping)["sha256"]
            self.assertNotEqual(changed, added)

    def test_payload_validation_rejects_a_blob_target_at_the_wrong_revision(self) -> None:
        root = Path(__file__).resolve().parents[1]
        rows = migration.issue_snapshot(root)
        mapping = migration.load_mapping(root / "docs" / "wayfinder" / "hosted-identities.json", rows)
        input_snapshot = migration.canonical_input_manifest(root, rows, mapping)
        payloads = migration.build_payloads(root, rows, mapping, input_snapshot)
        mutated = copy.deepcopy(payloads)
        target = next(
            item
            for item in mutated["issues"]["items"]
            if f"{migration.HOSTED_ROOT}/blob/{migration.HISTORICAL_LINK_COMMIT}/" in item["body"]
        )
        target["body"] = target["body"].replace(
            f"{migration.HOSTED_ROOT}/blob/{migration.HISTORICAL_LINK_COMMIT}/",
            f"{migration.HOSTED_ROOT}/blob/{'0' * 40}/",
            1,
        )
        with self.assertRaises(migration.MigrationError):
            migration.validate_payloads(root, rows, mapping, input_snapshot, mutated)

    def test_edges_only_report_endpoint_readiness(self) -> None:
        root = Path(__file__).resolve().parents[1]
        rows = migration.issue_snapshot(root)
        mapping = migration.load_mapping(root / "docs" / "wayfinder" / "hosted-identities.json", rows)
        input_snapshot = migration.canonical_input_manifest(root, rows, mapping)
        payloads = migration.build_payloads(root, rows, mapping, input_snapshot)
        self.assertTrue(payloads["edges"]["items"])
        self.assertTrue(
            all(
                edge["status"] in {"ready-to-publish", "pending-hosted-identities"}
                and edge["relationshipStatus"] == "unverified"
                and edge["relationshipReceipt"] is None
                for edge in payloads["edges"]["items"]
            )
        )


def run_git(root: Path, *arguments: str) -> str:
    result = subprocess.run(
        ["git", "-C", str(root), *arguments],
        check=True,
        capture_output=True,
        text=True,
    )
    return result.stdout


def write_issue(path: Path, local_id: str, title: str) -> None:
    metadata = (
        f'{{"id":"{local_id}","title":"{title}","status":"open","labels":[],"parent":null,'
        '"assignee":null,"blocked_by":[]}'
    )
    path.write_text(f"<!-- {metadata} -->\n# {title}\nQuestion\n", encoding="utf-8")


if __name__ == "__main__":
    unittest.main()
