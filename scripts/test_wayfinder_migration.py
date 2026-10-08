#!/usr/bin/env python3
"""Causal controls for the offline Wayfinder migration preparer."""

from __future__ import annotations

import copy
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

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

    def test_historical_link_survives_current_deletion_and_symlink_changes(self) -> None:
        with tempfile.TemporaryDirectory(prefix="wayfinder-migration-history-") as directory:
            root = Path(directory)
            source_path = root / "docs" / "wayfinder" / "issues" / "sample.md"
            source_path.parent.mkdir(parents=True)
            (root / "README.md").write_text("historical README\n", encoding="utf-8")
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
            markdown = "[Readme](../../../README.md)\n"

            before_unresolved: list[dict[str, str]] = []
            before = migration.rewrite_links(
                markdown,
                root=root,
                source_path=source_path,
                mapping={"identities": []},
                unresolved=before_unresolved,
                historical_revision=revision,
            )

            (root / "README.md").unlink()
            missing_unresolved: list[dict[str, str]] = []
            after_deletion = migration.rewrite_links(
                markdown,
                root=root,
                source_path=source_path,
                mapping={"identities": []},
                unresolved=missing_unresolved,
                historical_revision=revision,
            )
            self.assertEqual(after_deletion, before)
            self.assertEqual(missing_unresolved, [])

            (root / "current-target.md").write_text("current target\n", encoding="utf-8")
            (root / "README.md").symlink_to("current-target.md")
            symlink_unresolved: list[dict[str, str]] = []
            after_symlink = migration.rewrite_links(
                markdown,
                root=root,
                source_path=source_path,
                mapping={"identities": []},
                unresolved=symlink_unresolved,
                historical_revision=revision,
            )
            self.assertEqual(after_symlink, before)
            self.assertEqual(symlink_unresolved, [])

            (root / "current-target.md").write_text("changed current target\n", encoding="utf-8")
            changed_symlink_unresolved: list[dict[str, str]] = []
            after_symlink_target_change = migration.rewrite_links(
                markdown,
                root=root,
                source_path=source_path,
                mapping={"identities": []},
                unresolved=changed_symlink_unresolved,
                historical_revision=revision,
            )
            self.assertEqual(after_symlink_target_change, before)
            self.assertEqual(changed_symlink_unresolved, [])

    def test_unavailable_historical_revision_is_a_diagnostic(self) -> None:
        with tempfile.TemporaryDirectory(prefix="wayfinder-migration-revision-") as directory:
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

            with self.assertRaisesRegex(migration.MigrationError, "revision unavailable"):
                migration.rewrite_links(
                    "[Readme](../../../README.md)\n",
                    root=root,
                    source_path=source_path,
                    mapping={"identities": []},
                    unresolved=[],
                    historical_revision="0" * 40,
                )

    def test_input_manifest_uses_exact_issue_bytes_before_decoding(self) -> None:
        with tempfile.TemporaryDirectory(prefix="wayfinder-migration-bytes-") as directory:
            root = Path(directory)
            issue_directory = root / "docs" / "wayfinder" / "issues"
            issue_directory.mkdir(parents=True)
            (root / "scripts").mkdir()
            (root / "scripts" / "wayfinder_migration.py").write_text("fixture preparer\n", encoding="utf-8")
            write_issue(issue_directory / "one.md", "one", "One")
            mapping = fixture_mapping("one")

            lf = (issue_directory / "one.md").read_bytes()
            first_rows = migration.issue_snapshot(root)
            first_manifest = migration.canonical_input_manifest(root, first_rows, mapping)
            self.assertEqual(first_rows[0]["sourceSha256"], migration.sha256_bytes(lf))

            crlf = lf.replace(b"\n", b"\r\n")
            (issue_directory / "one.md").write_bytes(crlf)
            second_rows = migration.issue_snapshot(root)
            second_manifest = migration.canonical_input_manifest(root, second_rows, mapping)
            self.assertEqual(second_rows[0]["sourceSha256"], migration.sha256_bytes(crlf))
            self.assertNotEqual(first_rows[0]["sourceSha256"], second_rows[0]["sourceSha256"])
            self.assertNotEqual(first_manifest["sha256"], second_manifest["sha256"])

            with patch.object(Path, "read_text", side_effect=AssertionError("issue snapshot performed a second source read")):
                crlf_rows = migration.issue_snapshot(root)
                crlf_manifest = migration.canonical_input_manifest(root, crlf_rows, mapping)
                crlf_payloads = migration.build_payloads(root, crlf_rows, mapping, crlf_manifest)

            self.assertEqual(crlf_rows[0]["sourceSha256"], migration.sha256_bytes(crlf))
            self.assertNotIn("\r", crlf_rows[0]["source"])
            self.assertEqual(crlf_payloads["issues"]["items"][0]["body"], "Question\n")

    def test_input_manifest_changes_for_changed_and_added_inputs(self) -> None:
        with tempfile.TemporaryDirectory(prefix="wayfinder-migration-input-") as directory:
            root = Path(directory)
            issue_directory = root / "docs" / "wayfinder" / "issues"
            issue_directory.mkdir(parents=True)
            (root / "scripts").mkdir()
            (root / "scripts" / "wayfinder_migration.py").write_text("fixture preparer\n", encoding="utf-8")
            write_issue(issue_directory / "one.md", "one", "One")
            rows = migration.issue_snapshot(root)
            mapping = fixture_mapping("one")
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


def fixture_mapping(local_id: str) -> dict[str, object]:
    return {
        "schemaVersion": migration.SCHEMA_VERSION,
        "repository": migration.REPOSITORY,
        "historicalLinkRevision": dict(migration.HISTORICAL_LINK_REVISION),
        "mapLocalId": local_id,
        "migrationStatus": "pending-first-hosted-publication",
        "localIssueCount": 1,
        "verifiedHostedCount": 0,
        "pendingHostedCount": 1,
        "identities": [
            {
                "localId": local_id,
                "localTitle": local_id.title(),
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


if __name__ == "__main__":
    unittest.main()
