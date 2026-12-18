"""Non-service regression checks for qualification assertions."""

import unittest

import exporter_builder as qualification


class QualificationTests(unittest.TestCase):
    def test_repository_recipe_matches_reviewed_bytes(self):
        source = qualification.DOCKERFILE.read_bytes()
        self.assertEqual(
            qualification.verify_recipe(source), qualification.CANDIDATE_RECIPE_SHA256
        )
        self.assertRegex(
            qualification.CANDIDATE, r"^golang:1\.27\.5-alpine@sha256:[0-9a-f]{64}$"
        )

    def test_unreviewed_builder_requires_review(self):
        source = qualification.DOCKERFILE.read_bytes()
        for builder in (
            b"golang:1.27.4-alpine",
            b"golang:1.27.5-alpine",
            b"golang:1.27.5-alpine@sha256:" + b"0" * 64,
        ):
            with self.subTest(builder=builder), self.assertRaisesRegex(
                AssertionError, "unexpected exporter builder"
            ):
                qualification.verify_recipe(
                    source.replace(qualification.CANDIDATE.encode(), builder, 1)
                )

    def test_changed_line_endings_require_review(self):
        source = qualification.DOCKERFILE.read_bytes()
        with self.assertRaisesRegex(AssertionError, "differs from the reviewed recipe"):
            changed = source.replace(b"WORKDIR /src\n", b"WORKDIR /src\r\n")
            qualification.verify_recipe(changed)

    def test_changed_candidate_instruction_requires_review(self):
        source = qualification.DOCKERFILE.read_bytes() + b"\nENV unexpected=1\n"
        with self.assertRaisesRegex(AssertionError, "differs from the reviewed recipe"):
            qualification.verify_recipe(source)

    def test_missing_metric_fails(self):
        with self.assertRaises(AssertionError):
            qualification.verify_metrics("", {"enabled": 1})

    def test_wrong_metric_value_fails(self):
        text = "openbao_audit_archive_enabled" + qualification.LABELS + " 0\n"
        with self.assertRaises(AssertionError):
            qualification.verify_metrics(text, {"enabled": 1})

    def test_wrong_metric_labels_fail(self):
        with self.assertRaises(AssertionError):
            qualification.verify_metrics(
                'openbao_audit_archive_enabled{backend="other"} 1\n', {"enabled": 1}
            )

    def test_valid_metrics_pass(self):
        text = (
            "# TYPE openbao_audit_archive_enabled gauge\nopenbao_audit_archive_enabled"
            + qualification.LABELS
            + " 1\n"
        )
        qualification.verify_metrics(text, {"enabled": 1})

    def test_duplicate_metrics_fail(self):
        line = "openbao_audit_archive_enabled" + qualification.LABELS + " 1\n"
        with self.assertRaises(AssertionError):
            qualification.verify_metrics(line + line, {"enabled": 1})

    def test_scratch_rejects_root_user_and_extra_layers(self):
        image = {
            "Config": {"User": "0", "Entrypoint": ["/" + qualification.BINARY]},
            "RootFS": {"Layers": ["one"]},
        }
        with self.assertRaises(AssertionError):
            qualification.verify_scratch(image, b"\x7fELF")
        image["Config"]["User"] = "65532:65532"
        image["RootFS"]["Layers"].append("unexpected")
        with self.assertRaises(AssertionError):
            qualification.verify_scratch(image, b"\x7fELF")


if __name__ == "__main__":
    unittest.main()
