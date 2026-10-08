#!/usr/bin/env python3
"""Behavioral controls for the pinned Foldkit corpus importer.

These checks exercise the importer at its source, snapshot, and corpus-matrix
boundaries. They intentionally use only Python's standard library so the gate
can validate the reference corpus before any host package is installed.
"""

from __future__ import annotations

import importlib.util
import json
import pathlib
import shutil
import sys
import tempfile
import unittest
from unittest import mock


ROOT = pathlib.Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location(
    "import_foldkit_corpus", ROOT / "scripts" / "import_foldkit_corpus.py"
)
assert SPEC and SPEC.loader
MODULE = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = MODULE
SPEC.loader.exec_module(MODULE)


class CorpusImporterControls(unittest.TestCase):
    def test_pinned_snapshot_and_complete_matrix_are_source_backed(self) -> None:
        snapshot = ROOT / MODULE.SNAPSHOT_RELATIVE
        manifest = MODULE.validate_snapshot(snapshot)
        MODULE.validate_corpus_manifest(
            ROOT / MODULE.CORPUS_RELATIVE / "manifest.json", snapshot, ROOT
        )
        self.assertEqual(manifest["source"]["commit"], MODULE.COMMIT)
        self.assertEqual(manifest["selection"]["exampleDirectoryCount"], 34)
        self.assertEqual(len(manifest["files"]), MODULE.EXPECTED_FILE_COUNT)

    def test_corpus_matrix_uses_the_passed_snapshot_location(self) -> None:
        with tempfile.TemporaryDirectory(prefix="foldkit-corpus-path-") as temporary:
            repository_root = pathlib.Path(temporary)
            snapshot = repository_root / "captured" / "foldkit"
            matrix = MODULE.corpus_manifest_for(snapshot, repository_root)
            self.assertEqual(
                matrix["snapshot"]["path"], "captured/foldkit"
            )
            self.assertEqual(
                matrix["coverage"][0]["evidence"],
                ["captured/foldkit/examples/api-cache/package.json"],
            )
            with self.assertRaises(MODULE.CorpusImportError) as refusal:
                MODULE.corpus_manifest_for(
                    repository_root.parent / "outside", repository_root
                )
            self.assertIn("outside repository root", str(refusal.exception))

    def test_malformed_matrix_rows_have_actionable_diagnostics(self) -> None:
        with tempfile.TemporaryDirectory(prefix="foldkit-corpus-matrix-") as temporary:
            repository_root = pathlib.Path(temporary)
            snapshot = repository_root / MODULE.SNAPSHOT_RELATIVE
            for example in MODULE.EXAMPLE_IDS:
                target = snapshot / "examples" / example / "package.json"
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(
                    ROOT
                    / MODULE.SNAPSHOT_RELATIVE
                    / "examples"
                    / example
                    / "package.json",
                    target,
                )
            manifest_path = repository_root / MODULE.CORPUS_RELATIVE / "manifest.json"
            manifest_path.parent.mkdir(parents=True, exist_ok=True)
            original = json.loads(
                (ROOT / MODULE.CORPUS_RELATIVE / "manifest.json").read_text(
                    encoding="utf-8"
                )
            )

            cases = (
                (lambda value: value["coverage"].__setitem__(1, None), "row 1 must be an object"),
                (
                    lambda value: value["coverage"][1].pop("evidence"),
                    "row 1 has malformed fields (missing evidence)",
                ),
                (
                    lambda value: value["coverage"][1].__setitem__("status", "covered"),
                    "invalid corpus coverage status at row 1",
                ),
            )
            for mutate, expected_message in cases:
                with self.subTest(expected_message=expected_message):
                    manifest = json.loads(json.dumps(original))
                    mutate(manifest)
                    manifest_path.write_text(
                        json.dumps(manifest), encoding="utf-8"
                    )
                    with self.assertRaises(MODULE.CorpusImportError) as refusal:
                        MODULE.validate_corpus_manifest(
                            manifest_path, snapshot, repository_root
                        )
                    self.assertIn(expected_message, str(refusal.exception))

    def test_symlink_referent_must_be_listed_in_snapshot_manifest(self) -> None:
        with tempfile.TemporaryDirectory(prefix="foldkit-corpus-symlink-") as temporary:
            snapshot = pathlib.Path(temporary) / "snapshot"
            shutil.copytree(
                ROOT / MODULE.SNAPSHOT_RELATIVE,
                snapshot,
                symlinks=True,
            )
            manifest_path = snapshot / "manifest.json"
            manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
            manifest["files"] = [
                item for item in manifest["files"] if item["path"] != "AGENTS.md"
            ]
            manifest_path.write_text(json.dumps(manifest), encoding="utf-8")
            with self.assertRaises(MODULE.CorpusImportError) as refusal:
                MODULE.validate_snapshot(snapshot)
            self.assertIn(
                "snapshot symlink referent is absent from the manifest",
                str(refusal.exception),
            )

    def test_failed_capture_removes_unpublished_snapshot_and_stage(self) -> None:
        source = pathlib.Path("/home/exedev/.cache/repo/foldkit/foldkit")
        with tempfile.TemporaryDirectory(prefix="foldkit-corpus-capture-") as temporary:
            repository_root = pathlib.Path(temporary)
            original_write_json = MODULE.write_json

            def fail_corpus_manifest(path: pathlib.Path, value: object) -> None:
                if path.name.endswith("-corpus-manifest.json"):
                    raise OSError("injected corpus manifest publication failure")
                original_write_json(path, value)

            with mock.patch.object(
                MODULE, "write_json", side_effect=fail_corpus_manifest
            ):
                with self.assertRaisesRegex(
                    OSError, "injected corpus manifest publication failure"
                ):
                    MODULE.capture(source, repository_root)
            self.assertFalse(
                (repository_root / MODULE.SNAPSHOT_RELATIVE).exists()
            )
            self.assertFalse(
                (
                    repository_root / MODULE.CORPUS_RELATIVE / "manifest.json"
                ).exists()
            )
            parent = (repository_root / MODULE.SNAPSHOT_RELATIVE).parent
            self.assertEqual(list(parent.glob(".foldkit-capture-*")), [])


if __name__ == "__main__":
    unittest.main()
