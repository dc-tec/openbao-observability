"""Validate DCO sign-off trailers on every commit introduced by a pull request."""

import argparse
import re
import subprocess

SIGNOFF = re.compile(
    r"^Signed-off-by: [^<>\r\n]+ <[^<>\s@]+@[^<>\s@]+>$", re.IGNORECASE
)


def has_signoff(message):
    # Dependabot includes a YAML divider before its trailers. Do not truncate there.
    parsed = subprocess.run(
        ["git", "interpret-trailers", "--no-divider", "--parse"],
        input=message,
        text=True,
        capture_output=True,
        check=True,
    ).stdout
    footer = message.rstrip().rsplit("\n\n", 1)[-1]
    # Reject prose examples that Git can include in a permissive trailer block.
    if not all(
        re.fullmatch(r"[A-Za-z0-9-]+: .+", line) or line.startswith((" ", "\t"))
        for line in footer.splitlines()
    ):
        return False
    return any(SIGNOFF.fullmatch(line) for line in parsed.splitlines())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True)
    parser.add_argument("--head", required=True)
    args = parser.parse_args()
    for value in (args.base, args.head):
        if not re.fullmatch(r"[0-9a-f]{40}", value):
            parser.error("base and head must be full commit SHAs")
    commits = subprocess.check_output(
        ["git", "rev-list", "--reverse", args.base + ".." + args.head], text=True
    ).splitlines()
    if not commits:
        raise SystemExit("No pull request commits found")
    missing = []
    for commit in commits:
        message = subprocess.check_output(
            ["git", "show", "--no-patch", "--format=%B", commit], text=True
        )
        if not has_signoff(message):
            missing.append(commit)
    if missing:
        raise SystemExit("Missing or malformed DCO sign-off: " + ", ".join(missing))
    print(f"Verified DCO sign-off trailers on {len(commits)} commits")


if __name__ == "__main__":
    main()
