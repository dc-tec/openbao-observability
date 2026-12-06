"""Check real Git trailer parsing, including Dependabot's YAML footer."""

import unittest

from dco import has_signoff


class DCOTests(unittest.TestCase):
    def test_human_signoff(self):
        self.assertTrue(
            has_signoff(
                "ci: qualify\n\nSigned-off-by: Operator <operator@example.org>\n"
            )
        )

    def test_dependabot_yaml_divider(self):
        self.assertTrue(
            has_signoff(
                "deps: update\n\n---\nupdated-dependencies:\n- dependency-name: postgres\n...\n\nSigned-off-by: dependabot[bot] <support@github.com>\n"
            )
        )

    def test_missing_or_malformed_signoff(self):
        for body in (
            "",
            "Signed-off-by: missing-address",
            "Signed-off-by: User <bad>",
            "Discuss Signed-off-by: User <user@example.org> in docs",
        ):
            with self.subTest(body=body):
                self.assertFalse(has_signoff("subject\n\n" + body + "\n"))

    def test_prose_mention_is_not_a_trailer(self):
        self.assertFalse(
            has_signoff(
                "subject\n\nSigned-off-by: User <user@example.org>\nThis text follows the example.\n"
            )
        )


if __name__ == "__main__":
    unittest.main()
