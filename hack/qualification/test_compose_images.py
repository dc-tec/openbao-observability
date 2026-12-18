"""Offline checks for the Compose image qualification and its failure cases."""

import json
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import compose_images as testbed


class ComposeImages(unittest.TestCase):
    def test_refuse_local_execution(self):
        with (
            patch.dict(os.environ, {"GITHUB_ACTIONS": "false"}),
            patch.object(testbed, "docker") as call,
        ):
            with self.assertRaises(SystemExit):
                testbed.main()
            call.assert_not_called()

    def test_dashboard_query_uses_the_rendered_drilldown(self):
        query = testbed.query_expression()
        self.assertIn('request_id=~"qualification-[0-2]"', query)
        self.assertIn('operation=~"read"', query)
        self.assertNotIn("$", query)

    def test_reject_duplicate_and_unexpected_series(self):
        sample = testbed.PREFIX + "enabled" + testbed.LABELS + " 1\n"
        self.assertEqual(testbed.metrics(sample), {"enabled": 1})
        for text in (
            sample * 2,
            sample.replace("compose-demo", "another"),
            "unknown 1",
        ):
            with self.assertRaises(AssertionError):
                testbed.metrics(text)

    def test_exact_streams(self):
        with tempfile.TemporaryDirectory() as folder:
            expected = testbed.records(Path(folder))
            self.assertEqual(len(expected), 6)
            data = []
            result = {
                "status": "success",
                "data": {"resultType": "streams", "result": data},
            }
            for (node, stream), line in expected.items():
                labels = {
                    "node_id": node,
                    "cluster": "compose",
                    "component": "openbao",
                    "deployment_profile": "docker-compose",
                    "environment": "local",
                    "log_stream": stream,
                    "pod": "openbao-" + node,
                }
                data.append({"stream": labels, "values": [["1", line]]})
            self.assertTrue(testbed.matches(result, expected))
            last = data.pop()
            self.assertFalse(testbed.matches(result, expected))
            data.append(last)
            data.append(last)
            with self.assertRaises(AssertionError):
                testbed.matches(result, expected)
            data.pop()
            last["stream"]["node_id"] = "node3"
            with self.assertRaises(AssertionError):
                testbed.matches(result, expected)
            last["stream"]["node_id"] = "node2"
            last["values"] = [["1", json.dumps({"message": "different data"})]]
            with self.assertRaises(AssertionError):
                testbed.matches(result, expected)


if __name__ == "__main__":
    unittest.main()
